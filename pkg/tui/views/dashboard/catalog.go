package dashboard

import (
	"strconv"
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// CatalogEntry describes one widget type for `unifi dashboard
// --list-widgets --output json`.
type CatalogEntry struct {
	// Type is the name the widget is configured by.
	Type string `json:"type" yaml:"type"`

	// Title is the widget's default panel title.
	Title string `json:"title" yaml:"title"`

	// Description says what the widget shows.
	Description string `json:"description" yaml:"description"`

	// Options documents the widget's options.
	Options []widget.Setting `json:"options" yaml:"options"`
}

// CatalogEntries returns the widget catalog as data.
func CatalogEntries() []CatalogEntry {
	all := Widgets()
	entries := make([]CatalogEntry, 0, len(all))

	for _, implementation := range all {
		options := implementation.Settings()
		if options == nil {
			options = []widget.Setting{}
		}

		entries = append(entries, CatalogEntry{
			Type:        implementation.Type(),
			Title:       implementation.Title(),
			Description: implementation.Description(),
			Options:     options,
		})
	}

	return entries
}

// Catalog draws the widget catalog as a table: type, description and
// options.
func Catalog(catalogTheme theme.Theme, width int) string {
	entries := CatalogEntries()
	rows := make([][]table.Cell, 0, len(entries))

	for _, entry := range entries {
		names := make([]string, 0, len(entry.Options))

		for _, option := range entry.Options {
			name := option.Name
			if option.Default != "" && len(option.Default) <= 6 {
				name += "=" + option.Default
			}

			names = append(names, name)
		}

		rows = append(rows, []table.Cell{
			table.Toned(entry.Type, theme.TonePrimary),
			table.Text(entry.Description),
			table.Toned(strings.Join(names, ", "), theme.ToneMuted),
		})
	}

	return table.New(catalogTheme,
		table.WithColumns(table.Column{Header: "Type"}, table.Column{Header: "Description", Flex: true}, table.Column{Header: "Options"}),
		table.WithRows(rows...),
	).Render(width)
}

// itoa formats a whole number.
func itoa(value int) string {
	return strconv.Itoa(value)
}
