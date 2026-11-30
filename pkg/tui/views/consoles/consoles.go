// Package consoles renders the UniFi consoles of a UI account: the list
// shown by `unifi consoles get` and the detail view shown by
// `unifi consoles describe`.
//
//	consoles.go  the list
//	describe.go  the detail view
package consoles

import (
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Options tunes the views.
type Options struct {
	// Wide adds the columns of --output wide.
	Wide bool

	// Now is the current time, for relative durations.
	Now time.Time

	// CurrentID is the ID of the console the selected context talks to,
	// empty when it talks to none of them.
	CurrentID string
}

// List renders consoles as a table. The console of the selected context is
// marked and highlighted.
func List(listTheme theme.Theme, consoles []api.Console, width int, options Options) string {
	columns := []table.Column{
		{Header: ""},
		{Header: "Name", Flex: true},
		{Header: "Model", Flex: true},
		{Header: "Version"},
		{Header: "Status"},
		{Header: "IP"},
		{Header: "Access"},
		{Header: "Last seen", Align: table.Right},
	}

	if options.Wide {
		columns = append(columns, table.Column{Header: "ID"})
	}

	rows := make([][]table.Cell, 0, len(consoles))

	for _, console := range consoles {
		marker, nameTone := "", theme.ToneText
		if options.CurrentID != "" && console.ID == options.CurrentID {
			marker, nameTone = listTheme.Glyphs.ArrowRight, theme.TonePrimary
		}

		state, stateTone := State(console)
		cells := []table.Cell{
			table.Toned(marker, theme.TonePrimary),
			table.Toned(console.Name, nameTone),
			table.Text(orPlaceholder(console.Model)),
			table.Text(orPlaceholder(console.Version)),
			table.Toned(state, stateTone),
			table.Text(orPlaceholder(console.IPAddress)),
			table.Toned(Access(console), theme.ToneMuted),
			table.Toned(lastSeen(console, options.Now), theme.ToneMuted),
		}

		if options.Wide {
			cells = append(cells, table.Toned(console.ID, theme.ToneMuted))
		}

		rows = append(rows, cells)
	}

	return table.New(listTheme,
		table.WithColumns(columns...),
		table.WithRows(rows...),
		table.WithEmptyMessage("The account has no consoles."),
	).Render(width)
}

// State names a console's connection to the cloud and its tone.
func State(console api.Console) (string, theme.Tone) {
	if console.Online {
		return "online", theme.ToneSuccess
	}

	return "offline", theme.ToneDanger
}

// Access tells whether the account owns the console or was invited to it.
func Access(console api.Console) string {
	if console.Owner {
		return "owner"
	}

	return "invited"
}

// lastSeen renders when a console last reported state.
func lastSeen(console api.Console, now time.Time) string {
	return format.Since(now, console.LastSeen)
}

// orPlaceholder substitutes the placeholder for an empty value.
func orPlaceholder(value string) string {
	if value == "" {
		return format.Placeholder
	}

	return value
}
