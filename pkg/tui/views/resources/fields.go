package resources

import (
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/keyvalue"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Field is one labeled value of a curated selection of fields.
type Field struct {
	// Label is the human name of the field.
	Label string

	// Value is the field's value as stored in the spec; nil when unset.
	Value any

	// Source says where the value lives, for example "mgmt.auto_upgrade".
	Source string
}

// Fields renders a curated selection of fields under a title, as the
// shortcut commands of `unifi settings` show them. With wide, it becomes a
// table that also says where every value lives.
func Fields(fieldsTheme theme.Theme, title string, fields []Field, width int, wide bool) string {
	heading := fieldsTheme.Title().Render(title)

	if wide {
		rows := make([][]table.Cell, 0, len(fields))
		for _, field := range fields {
			rows = append(rows, []table.Cell{table.Text(field.Label), cell(field.Value, resource.Column{}, nil, true), table.Toned(field.Source, theme.ToneMuted)})
		}

		return layout.Rows(1, heading, table.New(fieldsTheme,
			table.WithColumns(table.Column{Header: "Setting"}, table.Column{Header: "Value", Flex: true}, table.Column{Header: "Field"}),
			table.WithRows(rows...),
		).Render(width))
	}

	pairs := make([]keyvalue.Pair, 0, len(fields))
	for _, field := range fields {
		pairs = append(pairs, fieldPair(field))
	}

	return layout.Rows(1, heading,
		keyvalue.New(fieldsTheme, keyvalue.WithPairs(pairs...), keyvalue.WithWrap(true)).Render(width))
}

// fieldPair renders one field.
func fieldPair(field Field) keyvalue.Pair {
	if flag, isBool := field.Value.(bool); isBool {
		return keyvalue.Toned(field.Label, format.Bool(flag), boolTone(flag, false))
	}

	return keyvalue.Item(field.Label, Compact(field.Value))
}
