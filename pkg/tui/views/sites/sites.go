// Package sites renders the sites of a controller: the list shown by
// `unifi sites get`.
package sites

import (
	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Entry is one site of a controller.
type Entry struct {
	// Name is the site's display name.
	Name string `json:"name" yaml:"name"`

	// ID is the site's identifier in the official API.
	ID string `json:"id" yaml:"id"`

	// InternalReference is the short key the controller's internal API uses
	// for the site.
	InternalReference string `json:"internalReference" yaml:"internalReference"`

	// Current reports whether commands act on the site by default.
	Current bool `json:"current" yaml:"current"`
}

// Entries marks the site commands act on among a controller's sites.
// currentID is the ID of that site, empty when none is selected.
func Entries(sites []api.Site, currentID string) []Entry {
	entries := make([]Entry, 0, len(sites))

	for _, site := range sites {
		entries = append(entries, Entry{
			Name:              site.Name,
			ID:                site.ID,
			InternalReference: site.InternalReference,
			Current:           currentID != "" && site.ID == currentID,
		})
	}

	return entries
}

// List renders sites as a table. The current site is marked and highlighted.
func List(listTheme theme.Theme, entries []Entry, width int) string {
	rows := make([][]table.Cell, 0, len(entries))

	for _, entry := range entries {
		marker, nameTone := "", theme.ToneText
		if entry.Current {
			marker, nameTone = listTheme.Glyphs.ArrowRight, theme.TonePrimary
		}

		rows = append(rows, []table.Cell{
			table.Toned(marker, theme.TonePrimary),
			table.Toned(entry.Name, nameTone),
			table.Text(entry.InternalReference),
			table.Toned(entry.ID, theme.ToneMuted),
		})
	}

	return table.New(listTheme,
		table.WithColumns(
			table.Column{Header: ""},
			table.Column{Header: "Name", Flex: true},
			table.Column{Header: "Reference", Flex: true},
			table.Column{Header: "ID", Flex: true},
		),
		table.WithRows(rows...),
		table.WithEmptyMessage("The controller reports no sites for this API key."),
	).Render(width)
}
