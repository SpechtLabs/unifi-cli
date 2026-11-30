// Package devices renders UniFi devices: the list shown by
// `unifi devices get` and the detail view shown by `unifi devices describe`.
//
//	devices.go   the list and the shared labels
//	describe.go  the detail view
//	upgrade.go   the list of pending firmware updates
package devices

import (
	"slices"
	"strconv"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/status"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Options tunes the device views.
type Options struct {
	// Wide adds the columns of --output wide.
	Wide bool

	// Now is the current time, for relative durations.
	Now time.Time
}

// nameWidth is the narrowest the name column is truncated to before less
// important columns are left out: a name is what identifies a device.
const nameWidth = 18

// uplinkWidth is the narrowest the uplink column is truncated to before it
// is left out: half a device name without its port tells nothing.
const uplinkWidth = 16

// column is one column of the device table with the cell it shows.
type column struct {
	// header is the column as the table sees it.
	header table.Column

	// cell renders the column's cell of a device.
	cell func(listTheme theme.Theme, device api.Device) table.Cell
}

// columns lists the columns of the device table in display order.
func columns(options Options) []column {
	all := []column{
		{header: table.Column{Header: ""}, cell: markCell},
		{header: table.Column{Header: "Name", Flex: true, MinWidth: nameWidth}, cell: nameCell},
		{header: table.Column{Header: "Type"}, cell: typeCell},
		{header: table.Column{Header: "Model", Flex: true, Priority: 3}, cell: modelCell},
		{header: table.Column{Header: "IP", Priority: 7}, cell: ipCell},
		{header: table.Column{Header: "State"}, cell: stateCell},
		{header: table.Column{Header: "Clients", Align: table.Right, Priority: 6}, cell: clientsCell},
		{header: table.Column{Header: "Uptime", Align: table.Right, Priority: 4}, cell: uptimeCell},
		{header: table.Column{Header: "Version", Priority: 5}, cell: versionCell},
		{header: table.Column{Header: "Uplink", Flex: true, MinWidth: uplinkWidth, Priority: 2}, cell: uplinkCell},
	}

	if !options.Wide {
		return all
	}

	return slices.Concat(all, []column{
		{header: table.Column{Header: "MAC", Priority: 1}, cell: macCell},
		{header: table.Column{Header: "CPU", Align: table.Right, Priority: 1}, cell: cpuCell},
		{header: table.Column{Header: "Memory", Align: table.Right, Priority: 1}, cell: memoryCell},
		{header: table.Column{Header: "Traffic", Align: table.Right, Priority: 1}, cell: trafficCell},
		{header: table.Column{Header: "Update", Priority: 1}, cell: updateCell},
	})
}

// List renders devices as a table. On a terminal too narrow for every
// column the table leaves out the least important ones, except in the wide
// form, which always shows every column and may exceed the width.
func List(listTheme theme.Theme, devices []api.Device, width int, options Options) string {
	// The wide form shows everything in full, however wide that gets.
	if options.Wide {
		width = 0
	}

	shown := columns(options)

	headers := make([]table.Column, 0, len(shown))
	for _, current := range shown {
		headers = append(headers, current.header)
	}

	rows := make([][]table.Cell, 0, len(devices))

	for _, device := range devices {
		cells := make([]table.Cell, 0, len(shown))
		for _, current := range shown {
			cells = append(cells, current.cell(listTheme, device))
		}

		rows = append(rows, cells)
	}

	return table.New(listTheme,
		table.WithColumns(headers...),
		table.WithRows(rows...),
		table.WithEmptyMessage("No devices match."),
		table.WithEveryColumn(options.Wide),
	).Render(width)
}

// markCell renders the state mark.
func markCell(listTheme theme.Theme, device api.Device) table.Cell {
	_, tone := StateLabel(device.State)

	return table.Toned(status.Glyph(listTheme.Glyphs, tone), tone)
}

// nameCell renders the device's name.
func nameCell(_ theme.Theme, device api.Device) table.Cell {
	return table.Text(DisplayName(device))
}

// typeCell renders the device's role.
func typeCell(_ theme.Theme, device api.Device) table.Cell {
	return table.Text(TypeLabel(device.Type))
}

// modelCell renders the hardware model.
func modelCell(_ theme.Theme, device api.Device) table.Cell {
	return table.Toned(orPlaceholder(device.Model), theme.ToneMuted)
}

// ipCell renders the management address.
func ipCell(_ theme.Theme, device api.Device) table.Cell {
	return table.Text(orPlaceholder(device.IP))
}

// stateCell renders the state in its tone.
func stateCell(_ theme.Theme, device api.Device) table.Cell {
	state, tone := StateLabel(device.State)
	if device.State == api.DevicePendingAdoption {
		state = "Pending"
	}

	return table.Toned(state, tone)
}

// clientsCell renders the client count, quiet for devices that are not
// online.
func clientsCell(_ theme.Theme, device api.Device) table.Cell {
	if device.State != api.DeviceOnline {
		return table.Toned(format.Placeholder, theme.ToneSubtle)
	}

	return table.Text(strconv.Itoa(device.Clients))
}

// uptimeCell renders how long a device has been running.
func uptimeCell(_ theme.Theme, device api.Device) table.Cell {
	if device.State != api.DeviceOnline || device.Uptime <= 0 {
		return table.Toned(format.Placeholder, theme.ToneSubtle)
	}

	return table.Text(format.Duration(device.Uptime))
}

// uplinkCell renders what the device is connected to.
func uplinkCell(listTheme theme.Theme, device api.Device) table.Cell {
	return table.Toned(UplinkLabel(listTheme.Glyphs, device), theme.ToneMuted)
}

// macCell renders the MAC address.
func macCell(_ theme.Theme, device api.Device) table.Cell {
	return table.Toned(device.MAC, theme.ToneMuted)
}

// cpuCell renders the CPU utilization.
func cpuCell(_ theme.Theme, device api.Device) table.Cell {
	return loadCell(device.CPUPercent, device.State == api.DeviceOnline)
}

// memoryCell renders the memory utilization.
func memoryCell(_ theme.Theme, device api.Device) table.Cell {
	return loadCell(device.MemoryPercent, device.State == api.DeviceOnline)
}

// trafficCell renders the total traffic.
func trafficCell(_ theme.Theme, device api.Device) table.Cell {
	if device.TxBytes+device.RxBytes <= 0 {
		return table.Toned(format.Placeholder, theme.ToneSubtle)
	}

	return table.Text(format.Bytes(device.TxBytes + device.RxBytes))
}

// DisplayName returns a device's name, falling back to its model and MAC
// address for devices that were never named, such as ones pending adoption.
func DisplayName(device api.Device) string {
	switch {
	case device.Name != "":
		return device.Name
	case device.Model != "":
		return device.Model
	}

	return device.MAC
}

// TypeLabel names a device's role.
func TypeLabel(deviceType api.DeviceType) string {
	switch deviceType {
	case api.DeviceGateway:
		return "Gateway"
	case api.DeviceSwitch:
		return "Switch"
	case api.DeviceAccessPoint:
		return "AP"
	case api.DeviceOther:
		return "Other"
	}

	return "Other"
}

// TypeName names a device's role in full, as in "Access point".
func TypeName(deviceType api.DeviceType) string {
	if deviceType == api.DeviceAccessPoint {
		return "Access point"
	}

	return TypeLabel(deviceType)
}

// StateLabel names a device state and returns the tone it is shown in.
func StateLabel(state api.DeviceState) (string, theme.Tone) {
	switch state {
	case api.DeviceOnline:
		return "Online", theme.ToneSuccess
	case api.DeviceOffline:
		return "Offline", theme.ToneDanger
	case api.DevicePendingAdoption:
		return "Pending adoption", theme.ToneWarning
	case api.DeviceUpdating:
		return "Updating", theme.ToneInfo
	case api.DeviceAdopting:
		return "Adopting", theme.ToneInfo
	case api.DeviceUnknown:
		return "Unknown", theme.ToneMuted
	}

	return "Unknown", theme.ToneMuted
}

// UplinkLabel describes what a device is connected to, as in
// "Core Switch #18" or, for a mesh link, "AP Living Room" with the wireless
// mark.
func UplinkLabel(glyphs theme.Glyphs, device api.Device) string {
	uplink := device.Uplink
	if uplink == nil || (uplink.DeviceName == "" && uplink.DeviceMAC == "") {
		return format.Placeholder
	}

	name := uplink.DeviceName
	if name == "" {
		name = uplink.DeviceMAC
	}

	switch {
	case uplink.Wireless:
		return name + " " + glyphs.Wireless
	case uplink.PortIdx > 0:
		return name + " #" + strconv.Itoa(uplink.PortIdx)
	}

	return name
}

// versionCell renders the firmware version, marked when an update waits.
func versionCell(listTheme theme.Theme, device api.Device) table.Cell {
	if device.Version == "" {
		return table.Toned(format.Placeholder, theme.ToneSubtle)
	}

	if device.Upgradable {
		return table.Toned(device.Version+" "+listTheme.Glyphs.ArrowUp, theme.ToneWarning)
	}

	return table.Text(device.Version)
}

// updateCell renders the firmware version an update would install.
func updateCell(_ theme.Theme, device api.Device) table.Cell {
	switch {
	case !device.Upgradable:
		return table.Toned(format.Placeholder, theme.ToneSubtle)
	case device.UpgradeVersion == "":
		return table.Toned("available", theme.ToneWarning)
	}

	return table.Toned(device.UpgradeVersion, theme.ToneWarning)
}

// loadCell renders a utilization percentage with a tone by pressure.
func loadCell(percent float64, online bool) table.Cell {
	if !online {
		return table.Toned(format.Placeholder, theme.ToneSubtle)
	}

	return table.Toned(format.Percent(percent), LoadTone(percent))
}

// LoadTone maps a utilization percentage to a tone.
func LoadTone(percent float64) theme.Tone {
	switch {
	case percent >= 90:
		return theme.ToneDanger
	case percent >= 70:
		return theme.ToneWarning
	}

	return theme.ToneText
}

// orPlaceholder returns the placeholder for an empty value.
func orPlaceholder(value string) string {
	if value == "" {
		return format.Placeholder
	}

	return value
}
