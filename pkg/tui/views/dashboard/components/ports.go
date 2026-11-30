package components

import (
	"fmt"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/portgrid"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// ports shows the faceplate of one switch.
type ports struct{}

func (ports) Type() string { return "ports" }

func (ports) Sources() []dashboard.Part { return []dashboard.Part{dashboard.PartDevices} }

func (ports) Title() string { return "Ports" }
func (ports) Grows() bool   { return false }
func (ports) Listing() bool { return false }

func (ports) Description() string {
	return "Faceplate of a switch: every port colored by link speed, with PoE and uplink marks"
}

func (ports) Settings() []widget.Setting {
	return []widget.Setting{
		{Name: "device", Description: "name of the switch or gateway to show", Default: "the switch with the most ports"},
	}
}

func (ports) Height(snapshot dashboard.Snapshot, width int, options widget.Options) int {
	device, found := portsDevice(snapshot.Devices, options)
	if !found {
		return 2
	}

	return layout.Height(faceplate(theme.Default(theme.Dark), device, true).Render(width))
}

func (ports) Frame(widgetTheme theme.Theme, snapshot dashboard.Snapshot, _ int, options widget.Options) widget.Frame {
	device, found := portsDevice(snapshot.Devices, options)
	if !found {
		return widget.Frame{}
	}

	up, watts := 0, 0.0

	for _, port := range device.Ports {
		if port.Up {
			up++
		}

		if port.PoEActive {
			watts += port.PoEWatts
		}
	}

	frame := widget.Frame{Subtitle: device.Name, Footer: fmt.Sprintf("%d of %d up", up, len(device.Ports))}
	if watts > 0 {
		frame.Footer += widgetTheme.Glyphs.Between() + fmt.Sprintf("%.1f W PoE", watts)
	}

	return frame
}

func (ports) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, height int, options widget.Options) string {
	if failed := failure(widgetTheme, snapshot, width, dashboard.PartDevices); failed != "" {
		return failed
	}

	device, found := portsDevice(snapshot.Devices, options)
	if !found {
		wanted := options.String("device", "")
		if wanted == "" {
			return hint(widgetTheme, width, "The site has no device with ports.")
		}

		return hint(widgetTheme, width, fmt.Sprintf("No device named %q has ports. Set the widget's `device` option to one of: %s.",
			wanted, strings.Join(portDeviceNames(snapshot.Devices), ", ")))
	}

	withLegend := faceplate(widgetTheme, device, true).Render(width)
	if layout.Height(withLegend) <= height {
		return withLegend
	}

	return faceplate(widgetTheme, device, false).Render(width)
}

// faceplate builds the port grid of a device.
func faceplate(widgetTheme theme.Theme, device api.Device, legend bool) portgrid.Grid {
	gridPorts := make([]portgrid.Port, 0, len(device.Ports))

	for _, port := range device.Ports {
		gridPorts = append(gridPorts, portgrid.Port{
			Idx:       port.Idx,
			Up:        port.Up,
			Enabled:   port.Enabled,
			SpeedMbps: port.SpeedMbps,
			PoE:       port.PoEActive,
			Uplink:    port.Uplink,
			SFP:       strings.HasPrefix(strings.ToUpper(port.Connector), "SFP"),
		})
	}

	return portgrid.New(widgetTheme, portgrid.WithPorts(gridPorts...), portgrid.WithoutLegend(!legend))
}

// portsDevice selects the device to show: the one named by the "device"
// option, else the adopted switch with the most ports.
func portsDevice(all []api.Device, options widget.Options) (api.Device, bool) {
	wanted := strings.ToLower(options.String("device", ""))
	selected, found := api.Device{}, false

	for _, device := range sortedDevices(all) {
		if len(device.Ports) == 0 {
			continue
		}

		if wanted != "" {
			if strings.ToLower(device.Name) == wanted {
				return device, true
			}

			continue
		}

		if device.Type == api.DeviceSwitch && device.State == api.DeviceOnline && len(device.Ports) > len(selected.Ports) {
			selected, found = device, true
		}
	}

	return selected, found
}

// portDeviceNames lists the devices that have ports.
func portDeviceNames(all []api.Device) []string {
	names := []string{}

	for _, device := range sortedDevices(all) {
		if len(device.Ports) > 0 {
			names = append(names, device.Name)
		}
	}

	return names
}
