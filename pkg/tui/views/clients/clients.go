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

	// UplinkPortName is the name of the switch port a wired client is
	// plugged into, for the detail view. Empty when it is not known.
	UplinkPortName string
}

// nameWidth is the narrowest the name column is truncated to before less
// important columns are left out: a name is what identifies a client.
const nameWidth = 16

// uplinkWidth is the narrowest the uplink column is truncated to before it
// is left out: half a device name without its port tells nothing.
const uplinkWidth = 16

// List renders clients as a table. On a terminal too narrow for every
// column the table leaves out the least important ones (first the uplink,
// then the network, then the rates) before it shortens names, except in the
// wide form, which always shows every column and may exceed the width.
func List(listTheme theme.Theme, clients []api.Client, width int, options Options) string {
	columns := []table.Column{
		{Header: "Name", Flex: true, MinWidth: nameWidth},
		{Header: "IP", Priority: 6},
		{Header: "Connection"},
		{Header: "Network", Flex: true, Priority: 3},
		{Header: "Uplink", Flex: true, MinWidth: uplinkWidth, Priority: 2},
		{Header: "Experience", Align: table.Right, Priority: 5},
		{Header: "Down", Align: table.Right, Priority: 4},
		{Header: "Up", Align: table.Right, Priority: 4},
	}

	if options.Wide {
		columns = append(columns,
			table.Column{Header: "MAC", Priority: 1},
			table.Column{Header: "Vendor", Flex: true, Priority: 1},
			table.Column{Header: "Signal", Align: table.Right, Priority: 1},
			table.Column{Header: "Usage", Align: table.Right, Priority: 1},
			table.Column{Header: "Connected", Align: table.Right, Priority: 1},
		)
	}

	rows := make([][]table.Cell, 0, len(clients))
	for _, client := range clients {
		rows = append(rows, row(client, options))
	}

	// The wide form shows everything in full, however wide that gets.
	if options.Wide {
		width = 0
	}

	return table.New(listTheme,
		table.WithColumns(columns...),
		table.WithRows(rows...),
		table.WithEmptyMessage("No clients match."),
		table.WithEveryColumn(options.Wide),
	).Render(width)
}

// row renders one client.
func row(client api.Client, options Options) []table.Cell {
	nameTone := theme.ToneText
	if client.Blocked {
		nameTone = theme.ToneDanger
	}

	connection, connectionTone := ConnectionLabel(client)

	cells := []table.Cell{
		table.Toned(client.Name, nameTone),
		table.Text(orPlaceholder(client.IP)),
		table.Toned(connection, connectionTone),
		table.Text(orPlaceholder(client.Network)),
		table.Toned(uplink(client), theme.ToneMuted),
		experience(client),
		rate(client, client.TxRateBps),
		rate(client, client.RxRateBps),
	}

	if options.Wide {
		cells = append(cells,
			table.Toned(client.MAC, theme.ToneMuted),
			table.Text(orPlaceholder(client.Vendor)),
			signal(client),
			usage(client),
			connected(client, options),
		)
	}

	return cells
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

	return table.Toned(strconv.Itoa(client.Experience)+"%", ExperienceTone(client.Experience))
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

// orPlaceholder returns the placeholder for an empty value.
func orPlaceholder(value string) string {
	if value == "" {
		return format.Placeholder
	}

	return value
}
