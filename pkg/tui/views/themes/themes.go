// Package themes renders the screens of `unifi theme`: the list of available
// themes and the preview that shows a theme on real components.
//
//	themes.go   the list
//	preview.go  the showcase of one theme and the gallery of all of them
//	sample.go   the fixed sample data the showcase renders
//	paint.go    painting a block on a scheme's background
package themes

import (
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Entry is one theme in the list.
type Entry struct {
	// Name is the theme's name.
	Name string `json:"name" yaml:"name"`

	// Description is the theme's one-line description.
	Description string `json:"description" yaml:"description"`

	// Builtin reports whether the theme ships with the binary.
	Builtin bool `json:"builtin" yaml:"builtin"`

	// Current reports whether the theme is the configured one.
	Current bool `json:"current" yaml:"current"`
}

// Entries marks the configured theme among the catalog's entries.
func Entries(entries []theme.Entry, current string) []Entry {
	listed := make([]Entry, 0, len(entries))

	for _, entry := range entries {
		listed = append(listed, Entry{
			Name:        entry.Name,
			Description: entry.Description,
			Builtin:     entry.Builtin,
			Current:     entry.Name == current,
		})
	}

	return listed
}

// List renders the themes as a table with a mark on the current one.
func List(listTheme theme.Theme, entries []Entry, width int) string {
	rows := make([][]table.Cell, 0, len(entries))

	for _, entry := range entries {
		mark, nameTone := "", theme.ToneText
		if entry.Current {
			mark, nameTone = listTheme.Glyphs.Dot, theme.TonePrimary
		}

		source, sourceTone := "built-in", theme.ToneMuted
		if !entry.Builtin {
			source, sourceTone = "user", theme.ToneSecondary
		}

		rows = append(rows, []table.Cell{
			table.Toned(mark, theme.TonePrimary),
			table.Toned(entry.Name, nameTone),
			table.Toned(source, sourceTone),
			table.Text(entry.Description),
		})
	}

	return table.New(listTheme,
		table.WithColumns(
			table.Column{Header: ""},
			table.Column{Header: "Name"},
			table.Column{Header: "Source"},
			table.Column{Header: "Description", Flex: true},
		),
		table.WithRows(rows...),
		table.WithEmptyMessage("No themes are available."),
	).Render(width)
}
