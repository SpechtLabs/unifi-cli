package ports

import (
	"strconv"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/panel"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/portgrid"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// sfpPrefix is how the connector of an SFP cage starts.
const sfpPrefix = "SFP"

// Summary counts what a device's ports are doing.
type Summary struct {
	// Total is the number of ports.
	Total int

	// Up is the number of ports with link.
	Up int

	// Disabled is the number of administratively disabled ports.
	Disabled int

	// PoEPorts is the number of ports delivering power.
	PoEPorts int

	// PoEWatts is the power all ports deliver together.
	PoEWatts float64

	// PoECapable reports whether any port can supply power.
	PoECapable bool

	// Busiest is the port that delivers the most power; its Idx is zero
	// when no port delivers any.
	Busiest api.Port
}

// Summarize counts what a device's ports are doing.
func Summarize(device api.Device) Summary {
	summary := Summary{Total: len(device.Ports)}

	for _, port := range device.Ports {
		summary.PoECapable = summary.PoECapable || port.PoECapable

		if !port.Enabled {
			summary.Disabled++
		}

		if port.Up {
			summary.Up++
		}

		if port.PoEActive {
			summary.PoEPorts++
			summary.PoEWatts += port.PoEWatts

			if summary.Busiest.Idx == 0 || port.PoEWatts > summary.Busiest.PoEWatts {
				summary.Busiest = port
			}
		}
	}

	return summary
}

// Line renders the summary in one line, as in "18/26 up · PoE 68.9 W".
func (summary Summary) Line(glyphs theme.Glyphs) string {
	parts := []string{strconv.Itoa(summary.Up) + "/" + strconv.Itoa(summary.Total) + " up"}

	if summary.PoECapable {
		parts = append(parts, "PoE "+Watts(summary.PoEWatts))
	}

	return strings.Join(parts, " "+glyphs.Separator+" ")
}

// Faceplate renders a device's ports as a titled panel holding the switch
// faceplate, with the port summary in its border. An empty title names the
// panel after the device.
func Faceplate(faceTheme theme.Theme, title string, device api.Device, width int) string {
	if title == "" {
		title = device.Name
	}

	innerWidth := 0
	if width > 0 {
		innerWidth = panel.New(faceTheme).InnerWidth(width)
	}

	grid := portgrid.New(faceTheme,
		portgrid.WithPorts(gridPorts(device)...),
		portgrid.WithEmptyMessage("This device has no ports."),
	).Render(innerWidth)

	return panel.New(faceTheme,
		panel.WithTitle(title),
		panel.WithSubtitle(Summarize(device).Line(faceTheme.Glyphs)),
		panel.WithBody(grid),
	).Render(0, 0)
}

// gridPorts converts a device's ports for the faceplate.
func gridPorts(device api.Device) []portgrid.Port {
	ports := make([]portgrid.Port, 0, len(device.Ports))

	for _, port := range device.Ports {
		ports = append(ports, portgrid.Port{
			Idx:       port.Idx,
			Up:        port.Up,
			Enabled:   port.Enabled,
			SpeedMbps: port.SpeedMbps,
			PoE:       port.PoEActive,
			Uplink:    port.Uplink,
			SFP:       strings.HasPrefix(strings.ToUpper(port.Connector), sfpPrefix),
		})
	}

	return ports
}
