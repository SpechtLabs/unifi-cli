package resources

import (
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Kind is one row of the catalog of kinds.
type Kind struct {
	// Descriptor describes the kind.
	Descriptor resource.Descriptor

	// Verbs lists the verbs the kind's subject offers.
	Verbs []string
}

// Kinds renders the catalog of kinds: what each is called in manifests, which
// command manages it, which API serves it and what can be done with it.
func Kinds(kindsTheme theme.Theme, kinds []Kind, width int, options Options) string {
	columns := []table.Column{
		{Header: "Command"},
		{Header: "Kind"},
		{Header: "Plural"},
		{Header: "API"},
		{Header: "Verbs", Flex: true},
		{Header: "Description", Flex: true},
	}

	if options.Wide {
		columns = append(columns, table.Column{Header: "Path", Flex: true})
	}

	rows := make([][]table.Cell, 0, len(kinds))

	for _, kind := range kinds {
		descriptor := kind.Descriptor

		api := table.Toned("official", theme.ToneSuccess)
		if descriptor.Internal() {
			api = table.Toned("internal", theme.ToneWarning)
		}

		cells := []table.Cell{
			table.Toned("unifi "+descriptor.Command, theme.TonePrimary),
			table.Text(string(descriptor.Kind)),
			table.Toned(descriptor.Plural, theme.ToneMuted),
			api,
			table.Toned(strings.Join(kind.Verbs, ", "), theme.ToneMuted),
			table.Text(descriptor.Description),
		}

		if options.Wide {
			cells = append(cells, table.Toned(descriptor.Path, theme.ToneMuted))
		}

		rows = append(rows, cells)
	}

	return table.New(kindsTheme,
		table.WithColumns(columns...),
		table.WithRows(rows...),
		table.WithEmptyMessage("No kinds are registered."),
	).Render(width)
}
