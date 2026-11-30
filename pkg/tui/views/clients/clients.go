// Package clients renders network clients: the list shown by
// `unifi clients get` and the detail view shown by `unifi clients describe`.
//
//	clients.go   the list
//	describe.go  the detail view
package clients

import (
	"strconv"
	"strings"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Options tunes the list.
type Options struct {
	// Wide adds the columns of --output wide.
	Wide bool

	// Now is the current time, for relative durations.
	Now time.Time

	// SortKey is the key the list is sorted by, see the Sort constants.
	// The column it names is shown also in the default form.
	SortKey string

	// UplinkPortName is the name of the switch port a wired client is
	// plugged into, for the detail view. Empty when it is not known.
	UplinkPortName string
}

// The widths below which a flexible column is left out instead of being
// truncated further.
const (
	// nameWidth keeps names readable: a name is what identifies a client.
	nameWidth = 16

	// uplinkWidth keeps the uplink meaningful: half a device name without
	// its port tells nothing.
	uplinkWidth = 16
)

// The priorities of the columns a narrow terminal leaves out, lowest first:
// the identifiers of the wide form, then its other additions, then the
// columns of the default form from least to most telling. The column the
// list is sorted by always stays.
const (
	priorityIdentifier = iota + 1
	priorityWideDetail
	priorityUplink
	priorityNetwork
	priorityRates
	priorityExperience
	priorityIP
)

// The sort keys that order the list by a column only the wide form has.
const (
	SortSignal    = "signal"
	SortUsage     = "usage"
	SortConnected = "connected"
)

// List renders clients as a table at a width; see Table.
func List(listTheme theme.Theme, clients []api.Client, width int, options Options) string {
	return Table(listTheme, clients, options).Render(width)
}

// Table returns the client table. Rendered at the width of a terminal it
// leaves out the columns that do not fit, least important first: the uplink,
// then the network, then the rates, and in the wide form the identifiers
// before anything else; names are shortened last. Rendered without a width
// it shows every column in full.
//
// A list sorted by signal, usage or connection time shows that column also
// in the default form: an order nobody can see explains nothing.
func Table(listTheme theme.Theme, clients []api.Client, options Options) table.Table {
	columns := []table.Column{
		{Header: "Name", Flex: true, MinWidth: nameWidth},
		{Header: "IP", Priority: priorityIP},
		{Header: "Connection"},
		{Header: "Network", Flex: true, Priority: priorityNetwork},
		{Header: "Uplink", Flex: true, MinWidth: uplinkWidth, Priority: priorityUplink},
		{Header: "Experience", Align: table.Right, Priority: priorityExperience},
		{Header: "Down", Align: table.Right, Priority: priorityRates},
		{Header: "Up", Align: table.Right, Priority: priorityRates},
	}

	extras := extraColumns(options)
	for _, extra := range extras {
		columns = append(columns, extra.header)
	}

	if options.Wide {
		columns = whole(columns)
	}

	rows := make([][]table.Cell, 0, len(clients))

	for _, client := range clients {
		cells := row(client)
		for _, extra := range extras {
			cells = append(cells, extra.cell(client, options))
		}

		rows = append(rows, cells)
	}

	return table.New(listTheme,
		table.WithColumns(columns...),
		table.WithRows(rows...),
		table.WithEmptyMessage("No clients match."),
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

// extra is a column beyond the default ones.
type extra struct {
	header table.Column
	cell   func(client api.Client, options Options) table.Cell
}

// extraColumns lists the columns the wide form adds, or, in the default
// form, the one the list is sorted by.
func extraColumns(options Options) []extra {
	wide := []extra{
		{header: table.Column{Header: "MAC", Priority: priorityIdentifier}, cell: macCell},
		{header: table.Column{Header: "Vendor", Flex: true, Priority: priorityWideDetail}, cell: vendorCell},
		{header: table.Column{Header: "Signal", Align: table.Right, Priority: priorityWideDetail}, cell: signalCell},
		{header: table.Column{Header: "Usage", Align: table.Right, Priority: priorityWideDetail}, cell: usageCell},
		{header: table.Column{Header: "Connected", Align: table.Right, Priority: priorityWideDetail}, cell: connectedCell},
	}

	sortedBy := strings.ToLower(options.SortKey)

	shown := make([]extra, 0, len(wide))

	for _, column := range wide {
		isSortColumn := strings.EqualFold(column.header.Header, sortedBy)
		if isSortColumn {
			column.header.Priority = 0
		}

		if options.Wide || isSortColumn {
			shown = append(shown, column)
		}
	}

	return shown
}

// Footer counts the listed clients in one muted line, as in
// "48 clients · 1 blocked", so that a blocked client at the end of a long
// list is not overlooked. It is empty for an empty list.
func Footer(listTheme theme.Theme, clients []api.Client) string {
	if len(clients) == 0 {
		return ""
	}

	blocked, offline := 0, 0

	for _, client := range clients {
		switch {
		case client.Blocked:
			blocked++
		case !client.Online:
			offline++
		}
	}

	parts := []string{format.Plural(len(clients), "client", "clients")}

	if offline > 0 {
		parts = append(parts, strconv.Itoa(offline)+" offline")
	}

	if blocked > 0 {
		parts = append(parts, strconv.Itoa(blocked)+" blocked")
	}

	return listTheme.Style(theme.ToneMuted).Render(strings.Join(parts, " "+listTheme.Glyphs.Separator+" "))
}

// row renders the default columns of one client.
func row(client api.Client) []table.Cell {
	nameTone := theme.ToneText

	switch {
	case client.Blocked:
		nameTone = theme.ToneDanger
	case !client.Online:
		nameTone = theme.ToneMuted
	}

	connection, connectionTone := ConnectionLabel(client)

	return []table.Cell{
		table.Toned(client.Name, nameTone),
		table.Text(format.OrPlaceholder(client.IP)),
		table.Toned(connection, connectionTone),
		table.Text(format.OrPlaceholder(client.Network)),
		table.Toned(uplink(client), theme.ToneMuted),
		experience(client),
		rate(client, client.TxRateBps),
		rate(client, client.RxRateBps),
	}
}

// macCell renders the MAC address; VPN clients have none.
func macCell(client api.Client, _ Options) table.Cell {
	return table.Toned(format.OrPlaceholder(client.MAC), theme.ToneMuted)
}

// vendorCell renders the hardware vendor.
func vendorCell(client api.Client, _ Options) table.Cell {
	return table.Text(format.OrPlaceholder(client.Vendor))
}

// signalCell renders the signal strength.
func signalCell(client api.Client, _ Options) table.Cell {
	return signal(client)
}

// usageCell renders the traffic a client has caused.
func usageCell(client api.Client, _ Options) table.Cell {
	return usage(client)
}

// connectedCell renders since when a client is connected.
func connectedCell(client api.Client, options Options) table.Cell {
	return connected(client, options)
}

// ConnectionLabel describes how a client is connected, as in "wired",
// "WiFi 5 GHz", "VPN" or "blocked", and returns the tone it is shown in.
func ConnectionLabel(client api.Client) (string, theme.Tone) {
	switch {
	case client.Blocked:
		return "blocked", theme.ToneDanger
	case client.Type == api.ClientWireless:
		if client.Band == "" {
			return "WiFi", theme.ToneSecondary
		}

		return "WiFi " + BandLabel(client.Band), theme.ToneSecondary
	case client.Type == api.ClientVPN:
		return "VPN", theme.ToneInfo
	}

	return "wired", theme.TonePrimary
}

// BandLabel spaces a band the way it is written: "5GHz" as "5 GHz".
func BandLabel(band string) string {
	if number, found := strings.CutSuffix(band, "GHz"); found && number != "" && !strings.HasSuffix(number, " ") {
		return number + " GHz"
	}

	return band
}

// rate renders a current rate, quiet for clients that are not connected.
func rate(client api.Client, bitsPerSecond int64) table.Cell {
	if !client.Online && bitsPerSecond <= 0 {
		return table.Toned(format.Placeholder, theme.ToneSubtle)
	}

	return table.Text(format.Rate(bitsPerSecond))
}

// usage renders the traffic a client has caused, quiet when there is none.
func usage(client api.Client) table.Cell {
	if client.TxBytes+client.RxBytes <= 0 {
		return table.Toned(format.Placeholder, theme.ToneSubtle)
	}

	return table.Text(format.Bytes(client.TxBytes + client.RxBytes))
}

// connected renders since when a client is connected.
func connected(client api.Client, options Options) table.Cell {
	if client.ConnectedAt.IsZero() {
		return table.Toned(format.Placeholder, theme.ToneSubtle)
	}

	return table.Toned(format.Since(options.Now, client.ConnectedAt), theme.ToneMuted)
}

// uplink names the device, and for wired clients the port, a client is on.
func uplink(client api.Client) string {
	if client.UplinkDeviceName == "" {
		return format.Placeholder
	}

	if client.Type == api.ClientWired && client.UplinkPortIdx > 0 {
		return client.UplinkDeviceName + " #" + strconv.Itoa(client.UplinkPortIdx)
	}

	return client.UplinkDeviceName
}

// experience renders the experience score with a tone by quality.
func experience(client api.Client) table.Cell {
	if client.Experience <= 0 {
		return table.Toned(format.Placeholder, theme.ToneSubtle)
	}

	return table.Toned(format.Percent(float64(client.Experience)), ExperienceTone(client.Experience))
}

// ExperienceTone maps an experience score to a tone.
func ExperienceTone(score int) theme.Tone {
	switch {
	case score >= 80:
		return theme.ToneSuccess
	case score >= 50:
		return theme.ToneWarning
	}

	return theme.ToneDanger
}

// signal renders a wireless client's signal strength with a tone by quality.
func signal(client api.Client) table.Cell {
	if client.Type != api.ClientWireless || client.SignalDBm == 0 {
		return table.Toned(format.Placeholder, theme.ToneSubtle)
	}

	return table.Toned(format.Signal(client.SignalDBm), SignalTone(client.SignalDBm))
}

// SignalTone maps a signal strength to a tone.
func SignalTone(dbm int) theme.Tone {
	switch {
	case dbm >= -65:
		return theme.ToneSuccess
	case dbm >= -75:
		return theme.ToneWarning
	}

	return theme.ToneDanger
}
