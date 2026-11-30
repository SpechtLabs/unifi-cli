// Package ports renders switch ports: the per-switch overview, the port
// table of one device and the detail view of one port, all shown by
// `unifi ports get`.
//
//	ports.go      the port table of one device
//	faceplate.go  the faceplate panel and the port summary
//	overview.go   the per-switch overview
//	describe.go   the detail view of one port
package ports

import (
	"slices"
	"strconv"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Options tunes the port views.
type Options struct {
	// Wide adds the columns of --output wide.
	Wide bool

	// Filtered reports that the listed ports are a selection, so that an
	// empty list reads as "nothing matches" instead of "no ports".
	Filtered bool
}

// The widths below which the name column is left alone and less important
// columns are dropped instead: ports are managed by name.
const (
	nameWidth = 18
)

// The priorities of the columns a narrow terminal leaves out, lowest first:
// the additions of the wide form, then the columns of the default form from
// least to most telling.
const (
	priorityWideDetail = iota + 1
	priorityWideTotals
	priorityConnected
	priorityProfile
	priorityNetwork
	priorityRates
)

// column is one column of the port table with the cell it shows.
type column struct {
	// header is the column as the table sees it.
	header table.Column

	// cell renders the column's cell of a port.
	cell func(listTheme theme.Theme, port api.Port) table.Cell
}

// columns lists the columns of the port table in display order.
func columns(options Options) []column {
	all := []column{
		{header: table.Column{Header: "#", Align: table.Right}, cell: numberCell},
		{header: table.Column{Header: "Name", Flex: true, MinWidth: nameWidth}, cell: nameCell},
		{header: table.Column{Header: "Status"}, cell: statusCell},
		{header: table.Column{Header: "Speed", Align: table.Right}, cell: speedCell},
		{header: table.Column{Header: "PoE"}, cell: poeCell},
		{header: table.Column{Header: "Profile", Flex: true, Priority: priorityProfile}, cell: profileCell},
		{header: table.Column{Header: "Network", Flex: true, Priority: priorityNetwork}, cell: networkCell},
		{header: table.Column{Header: "Connected to", Flex: true, Priority: priorityConnected}, cell: connectedCell},
		{header: table.Column{Header: "Down", Align: table.Right, Priority: priorityRates}, cell: downCell},
		{header: table.Column{Header: "Up", Align: table.Right, Priority: priorityRates}, cell: upCell},
	}

	if !options.Wide {
		return all
	}

	return slices.Concat(all, []column{
		{header: table.Column{Header: "Connector", Priority: priorityWideDetail}, cell: connectorCell},
		{header: table.Column{Header: "Duplex", Priority: priorityWideDetail}, cell: duplexCell},
		{header: table.Column{Header: "Max", Align: table.Right, Priority: priorityWideDetail}, cell: maxSpeedCell},
		{header: table.Column{Header: "Sent", Align: table.Right, Priority: priorityWideTotals}, cell: sentCell},
		{header: table.Column{Header: "Received", Align: table.Right, Priority: priorityWideTotals}, cell: receivedCell},
	})
}

// List renders a device's faceplate followed by a table of ports. The
// faceplate always shows every port of the device; the table shows the given
// ports, which may be a selection; see Table.
func List(listTheme theme.Theme, device api.Device, ports []api.Port, width int, options Options) string {
	return layout.Rows(1, Faceplate(listTheme, "", device, width), Table(listTheme, device, ports, options).Render(width))
}

// Table returns the table of the given ports of a device. Rendered at the
// width of a terminal it leaves out the columns that do not fit, least
// important first, and shortens names last; rendered without a width it
// shows every column in full.
func Table(listTheme theme.Theme, device api.Device, ports []api.Port, options Options) table.Table {
	empty := "This device has no ports."
	if options.Filtered {
		empty = "No ports match."
	}

	shown := columns(options)

	headers := make([]table.Column, 0, len(shown))
	for _, current := range shown {
		headers = append(headers, current.header)
	}

	if options.Wide {
		headers = whole(headers)
	}

	rows := make([][]table.Cell, 0, len(ports))

	for _, port := range ports {
		port = NamingUplink(device, port)
		cells := make([]table.Cell, 0, len(shown))

		for _, current := range shown {
			cells = append(cells, current.cell(listTheme, port))
		}

		rows = append(rows, cells)
	}

	return table.New(listTheme,
		table.WithColumns(headers...),
		table.WithRows(rows...),
		table.WithEmptyMessage(empty),
	)
}

// whole keeps names untruncated for as long as a less important column can
// be left out instead: the wide form is asked for to see things in full,
// and the name is what tells the rows apart.
func whole(columns []table.Column) []table.Column {
	for index := range columns {
		if columns[index].Header == "Name" {
			columns[index].MinWidth = table.Whole
		}
	}

	return columns
}

// numberCell renders the port number.
func numberCell(_ theme.Theme, port api.Port) table.Cell {
	return table.Toned(strconv.Itoa(port.Idx), theme.ToneMuted)
}

// nameCell renders the port name, quiet for ports without link.
func nameCell(_ theme.Theme, port api.Port) table.Cell {
	if !port.Up {
		return table.Toned(port.Name, theme.ToneMuted)
	}

	return table.Text(port.Name)
}

// profileCell renders the assigned port profile.
func profileCell(_ theme.Theme, port api.Port) table.Cell {
	return table.Text(format.OrPlaceholder(port.Profile))
}

// networkCell renders the native network.
func networkCell(_ theme.Theme, port api.Port) table.Cell {
	return table.Text(format.OrPlaceholder(port.NativeNetwork))
}

// connectedCell renders what is seen on the port.
func connectedCell(_ theme.Theme, port api.Port) table.Cell {
	return table.Toned(format.OrPlaceholder(port.ConnectedTo), theme.ToneMuted)
}

// downCell renders the rate toward the connected device.
func downCell(_ theme.Theme, port api.Port) table.Cell {
	return rateCell(port, port.TxRateBps)
}

// upCell renders the rate from the connected device.
func upCell(_ theme.Theme, port api.Port) table.Cell {
	return rateCell(port, port.RxRateBps)
}

// connectorCell renders the physical connector.
func connectorCell(_ theme.Theme, port api.Port) table.Cell {
	return table.Toned(format.OrPlaceholder(port.Connector), theme.ToneMuted)
}

// duplexCell renders the duplex mode.
func duplexCell(_ theme.Theme, port api.Port) table.Cell {
	return table.Toned(duplex(port), theme.ToneMuted)
}

// maxSpeedCell renders the fastest speed the port supports.
func maxSpeedCell(_ theme.Theme, port api.Port) table.Cell {
	return table.Toned(format.Speed(port.MaxSpeedMbps), theme.ToneMuted)
}

// sentCell renders the bytes sent to the connected device.
func sentCell(_ theme.Theme, port api.Port) table.Cell {
	return table.Text(format.Bytes(port.TxBytes))
}

// receivedCell renders the bytes received from the connected device.
func receivedCell(_ theme.Theme, port api.Port) table.Cell {
	return table.Text(format.Bytes(port.RxBytes))
}

// StatusLabel returns a port's status in one word and its tone.
func StatusLabel(port api.Port) (string, theme.Tone) {
	switch {
	case !port.Enabled:
		return "Disabled", theme.ToneWarning
	case port.Up:
		return "Up", theme.ToneSuccess
	}

	return "Down", theme.ToneSubtle
}

// statusCell renders a port's status, marking the uplink.
func statusCell(listTheme theme.Theme, port api.Port) table.Cell {
	label, tone := StatusLabel(port)
	if port.Uplink {
		label += " " + listTheme.Glyphs.ArrowUp
	}

	return table.Toned(label, tone)
}

// speedCell renders the negotiated speed, toned like the faceplate.
func speedCell(_ theme.Theme, port api.Port) table.Cell {
	label, tone := SpeedLabel(port)

	return table.Toned(label, tone)
}

// SpeedLabel names the negotiated speed of a port, as in "2.5 GbE", in the
// tone the faceplate draws that speed in; a port without link gets the
// placeholder.
func SpeedLabel(port api.Port) (string, theme.Tone) {
	if !port.Up || port.SpeedMbps <= 0 {
		return format.Placeholder, theme.ToneSubtle
	}

	return format.Speed(port.SpeedMbps), SpeedTone(port.SpeedMbps)
}

// SpeedTone maps a link speed to the tone the faceplate draws it in.
func SpeedTone(mbps int) theme.Tone {
	switch {
	case mbps >= 10000:
		return theme.ToneSecondary
	case mbps >= 2500:
		return theme.TonePrimary
	case mbps >= 1000:
		return theme.ToneSuccess
	}

	return theme.ToneWarning
}

// PoELabel describes a port's PoE setting and draw, as in "auto 14.2 W",
// "auto", "off", or the placeholder for ports that cannot supply power.
func PoELabel(port api.Port) string {
	if !port.PoECapable {
		return format.Placeholder
	}

	label := poeModeLabel(port.PoEMode)
	if port.PoEActive {
		label += " " + Watts(port.PoEWatts)
	}

	return label
}

// poeCell renders the PoE column.
func poeCell(_ theme.Theme, port api.Port) table.Cell {
	switch {
	case !port.PoECapable:
		return table.Toned(format.Placeholder, theme.ToneSubtle)
	case port.PoEActive:
		return table.Toned(PoELabel(port), theme.ToneWarning)
	case port.PoEMode == api.PoEOff:
		return table.Toned(PoELabel(port), theme.ToneSubtle)
	}

	return table.Toned(PoELabel(port), theme.ToneMuted)
}

// poeModeLabel names a PoE mode the way the flags do.
func poeModeLabel(mode api.PoEMode) string {
	switch mode {
	case api.PoEAuto:
		return "auto"
	case api.PoEOff:
		return "off"
	case api.PoEPassthrough:
		return "passthrough"
	case api.PoE24V:
		return "24v"
	}

	if mode == "" {
		return "auto"
	}

	return string(mode)
}

// Watts formats a power draw, as in "14.2 W".
func Watts(watts float64) string {
	return strconv.FormatFloat(watts, 'f', 1, 64) + " W"
}

// rateCell renders a current rate, quiet for ports without traffic.
func rateCell(port api.Port, bitsPerSecond int64) table.Cell {
	if !port.Up || bitsPerSecond <= 0 {
		return table.Toned(format.Placeholder, theme.ToneSubtle)
	}

	return table.Text(format.Rate(bitsPerSecond))
}

// duplex names a link's duplex mode.
func duplex(port api.Port) string {
	switch {
	case !port.Up:
		return format.Placeholder
	case port.FullDuplex:
		return "full"
	}

	return "half"
}

// NamingUplink returns the port with what it is connected to filled in
// for the uplink port: controllers list the clients and downstream devices
// seen on a port, but not the upstream device the uplink leads to, which the
// device itself knows.
func NamingUplink(device api.Device, port api.Port) api.Port {
	if port.Uplink && port.ConnectedTo == "" && device.Uplink != nil {
		port.ConnectedTo = device.Uplink.DeviceName
	}

	return port
}
