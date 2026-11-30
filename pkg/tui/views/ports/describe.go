package ports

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

// The geometry of the detail view, in cells.
const (
	// defaultWidth is the width the view is laid out at when the output is
	// not a terminal.
	defaultWidth = 84

	// maxWidth caps the view on very wide terminals.
	maxWidth = 84

	// twoColumnWidth is the narrowest width at which the sections sit in
	// two columns.
	twoColumnWidth = 72

	// columnGap separates the two columns.
	columnGap = 4
)

// Describe renders everything known about one port of a device.
func Describe(describeTheme theme.Theme, device api.Device, port api.Port, width int, _ Options) string {
	switch {
	case width <= 0:
		width = defaultWidth
	case width > maxWidth:
		width = maxWidth
	}

	port = NamingUplink(device, port)
	label, tone := StatusLabel(port)

	state := status.Text(describeTheme, label, tone)
	if port.Uplink {
		state += describeTheme.Style(theme.ToneMuted).Render(" "+describeTheme.Glyphs.Separator+" ") +
			describeTheme.Style(theme.TonePrimary).Render("uplink")
	}

	blocks := []string{
		describeTheme.Title().Render(port.Name),
		describeTheme.Style(theme.ToneMuted).Render("port " + strconv.Itoa(port.Idx) + " of " + device.Name),
		state,
	}

	identity := keyvalue.Section{Title: "Port", Pairs: []keyvalue.Pair{
		keyvalue.Item("Number", strconv.Itoa(port.Idx)),
		keyvalue.Item("Connector", port.Connector),
		keyvalue.Item("Profile", port.Profile),
		keyvalue.Item("Native network", port.NativeNetwork),
		keyvalue.Item("Connected to", port.ConnectedTo),
	}}
	link := keyvalue.Section{Title: "Link", Pairs: []keyvalue.Pair{
		keyvalue.Toned("Status", label, tone),
		keyvalue.Item("Enabled", format.Bool(port.Enabled)),
		keyvalue.Item("Speed", linkSpeed(port)),
		keyvalue.Item("Max speed", format.Speed(port.MaxSpeedMbps)),
		keyvalue.Item("Duplex", duplex(port)),
	}}
	power := keyvalue.Section{Title: "Power over Ethernet", Pairs: poePairs(port)}
	traffic := keyvalue.Section{Title: "Traffic", Pairs: []keyvalue.Pair{
		keyvalue.Item("Down", format.Rate(port.TxRateBps)),
		keyvalue.Item("Up", format.Rate(port.RxRateBps)),
		keyvalue.Item("Sent", format.Bytes(port.TxBytes)),
		keyvalue.Item("Received", format.Bytes(port.RxBytes)),
	}}

	title := layout.Flow(width, 2, blocks...)

	if width < twoColumnWidth {
		return layout.Rows(1, title,
			keyvalue.New(describeTheme, keyvalue.WithSections(identity, link, power, traffic)).Render(width))
	}

	widths := layout.Split(width, columnGap, []int{1, 1})

	return layout.Rows(1, title, trimmed(layout.Columns(width, columnGap, []int{1, 1},
		keyvalue.New(describeTheme, keyvalue.WithSections(identity, power)).Render(widths[0]),
		keyvalue.New(describeTheme, keyvalue.WithSections(link, traffic)).Render(widths[1]),
	)))
}

// linkSpeed renders the negotiated speed of a port with link.
func linkSpeed(port api.Port) string {
	if !port.Up {
		return format.Placeholder
	}

	return format.Speed(port.SpeedMbps)
}

// poePairs lists a port's PoE setting and draw.
func poePairs(port api.Port) []keyvalue.Pair {
	if !port.PoECapable {
		return []keyvalue.Pair{keyvalue.Toned("Capable", "no", theme.ToneMuted)}
	}

	delivering := keyvalue.Toned("Delivering", "nothing", theme.ToneMuted)
	if port.PoEActive {
		delivering = keyvalue.Toned("Delivering", Watts(port.PoEWatts), theme.ToneWarning)
	}

	return []keyvalue.Pair{
		keyvalue.Item("Capable", "yes"),
		keyvalue.Item("Mode", poeModeLabel(port.PoEMode)),
		delivering,
	}
}

// trimmed removes the padding at the end of every line of a block. Columns
// pad their last column to its full width, which nothing follows.
func trimmed(block string) string {
	lines := strings.Split(block, "\n")
	for index, line := range lines {
		lines[index] = strings.TrimRight(line, " ")
	}

	return strings.Join(lines, "\n")
}
