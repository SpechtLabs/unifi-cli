package clients

import (
	"strconv"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/keyvalue"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/status"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Describe renders everything known about one client.
func Describe(describeTheme theme.Theme, client api.Client, width int, options Options) string {
	state, stateTone := "Online", theme.ToneSuccess

	switch {
	case client.Blocked:
		state, stateTone = "Blocked", theme.ToneDanger
	case !client.Online:
		state, stateTone = "Offline", theme.ToneMuted
	}

	title := layout.Flow(width, 2,
		describeTheme.Title().Render(client.Name),
		status.Text(describeTheme, state, stateTone),
	)

	sections := []keyvalue.Section{
		{Title: "Identity", Pairs: []keyvalue.Pair{
			keyvalue.Item("Hostname", client.Hostname),
			keyvalue.Item("MAC", client.MAC),
			keyvalue.Item("Vendor", client.Vendor),
			keyvalue.Item("Guest", format.Bool(client.Guest)),
		}},
		{Title: "Network", Pairs: []keyvalue.Pair{
			keyvalue.Item("IP", client.IP),
			keyvalue.Item("Network", client.Network),
			keyvalue.Item("VLAN", vlan(client)),
			connectedPair(client, options),
		}},
		{Title: "Connection", Pairs: connectionPairs(client, options)},
		{Title: "Traffic", Pairs: []keyvalue.Pair{
			keyvalue.Item("Download", format.Rate(client.TxRateBps)),
			keyvalue.Item("Upload", format.Rate(client.RxRateBps)),
			keyvalue.Item("Downloaded", format.Bytes(client.TxBytes)),
			keyvalue.Item("Uploaded", format.Bytes(client.RxBytes)),
		}},
	}

	return layout.Rows(1, title, keyvalue.New(describeTheme, keyvalue.WithSections(sections...)).Render(width))
}

// connectedPair tells since when a client is connected or, for one that is
// gone, when it last connected. A client the controller never saw connect
// has neither.
func connectedPair(client api.Client, options Options) keyvalue.Pair {
	switch {
	case client.ConnectedAt.IsZero():
		return keyvalue.Item("Connected", "")
	case client.Online && !client.Blocked:
		return keyvalue.Item("Connected", format.Since(options.Now, client.ConnectedAt))
	}

	return keyvalue.Item("Last connected", format.Since(options.Now, client.ConnectedAt))
}

// connectionPairs lists how a client is attached to the network.
func connectionPairs(client api.Client, options Options) []keyvalue.Pair {
	connection, connectionTone := ConnectionLabel(client)
	pairs := []keyvalue.Pair{keyvalue.Toned("Type", connection, connectionTone)}

	switch client.Type {
	case api.ClientWireless:
		pairs = append(pairs,
			keyvalue.Item("Access point", client.UplinkDeviceName),
			keyvalue.Item("SSID", client.SSID),
			keyvalue.Item("Band", BandLabel(client.Band)),
			keyvalue.Item("Channel", number(client.Channel)),
			keyvalue.Toned("Signal", format.Signal(client.SignalDBm), SignalTone(client.SignalDBm)),
		)
	case api.ClientWired:
		pairs = append(pairs,
			keyvalue.Item("Switch", client.UplinkDeviceName),
			keyvalue.Item("Port", port(client, options)),
		)
	case api.ClientVPN:
	}

	if client.Experience > 0 {
		pairs = append(pairs, keyvalue.Toned("Experience", format.Percent(float64(client.Experience)), ExperienceTone(client.Experience)))
	}

	return pairs
}

// port names the switch port a wired client is plugged into: by name and
// number when the name is known and says more than the number, as in
// "NAS (#26)", else by number.
func port(client api.Client, options Options) string {
	if client.UplinkPortIdx <= 0 {
		return ""
	}

	number := "#" + strconv.Itoa(client.UplinkPortIdx)
	name := options.UplinkPortName

	if name == "" || strings.EqualFold(name, "Port "+strconv.Itoa(client.UplinkPortIdx)) {
		return number
	}

	return name + " (" + number + ")"
}

// vlan renders a client's VLAN, empty when untagged.
func vlan(client api.Client) string {
	return number(client.VLAN)
}

// number renders a positive number, or nothing for zero.
func number(value int) string {
	if value <= 0 {
		return ""
	}

	return strconv.Itoa(value)
}
