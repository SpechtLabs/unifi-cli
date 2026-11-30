// Package resources renders configuration objects of any kind from their
// descriptor: the table shown by `unifi <kind> get`, the detail view shown by
// `unifi <kind> describe`, and the catalog shown by `unifi resources get`.
//
//	resources.go  the table of objects
//	describe.go   the detail view of one object
//	kinds.go      the catalog of kinds
//	fields.go     a labeled selection of fields
//	value.go      rendering of schema-less values
package resources

import (
	"strconv"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Options tunes the rendering of objects.
type Options struct {
	// Wide adds the columns of --output wide and the object IDs.
	Wide bool

	// NameHeader titles the name column. Empty means "Name".
	NameHeader string

	// References maps the identifiers of referenced kinds to object names.
	// Kinds that are missing leave their identifiers as they are.
	References map[api.Kind]map[string]string

	// Descriptions holds a short explanation per object name. When set, the
	// table gains a description column.
	Descriptions map[string]string
}

// List renders the objects of a kind as a table: the name, the kind's
// columns and, with Wide, its wide columns and the ID.
func List(listTheme theme.Theme, descriptor resource.Descriptor, manifests []api.Manifest, width int, options Options) string {
	shown := shownColumns(descriptor, options)

	columns := []table.Column{{Header: nameHeader(options), Flex: true}}
	for _, column := range shown {
		tableColumn := table.Column{Header: column.Header, Flex: column.Reference != ""}
		if numeric(manifests, column) {
			tableColumn.Align = table.Right
		}

		columns = append(columns, tableColumn)
	}

	if len(descriptor.Columns) == 0 {
		columns = append(columns, table.Column{Header: "Fields", Align: table.Right})
	}

	if options.Descriptions != nil {
		columns = append(columns, table.Column{Header: "Description", Flex: true})
	}

	if options.Wide {
		columns = append(columns, table.Column{Header: "ID"})
	}

	rows := make([][]table.Cell, 0, len(manifests))
	for _, manifest := range manifests {
		rows = append(rows, row(descriptor, manifest, shown, options))
	}

	return table.New(listTheme,
		table.WithColumns(columns...),
		table.WithRows(rows...),
		table.WithEmptyMessage("No "+descriptor.HumanPlural()+" found."),
	).Render(width)
}

// numeric reports whether a column holds numbers and nothing else, in which
// case it is right-aligned so that the digits line up.
func numeric(manifests []api.Manifest, column resource.Column) bool {
	if column.Join != "" || column.Reference != "" {
		return false
	}

	numbers := 0

	for _, manifest := range manifests {
		value, present := lookupAny(manifest, column.Path)
		if !present {
			continue
		}

		switch value.(type) {
		case int, int64, float64:
			numbers++
		default:
			return false
		}
	}

	return numbers > 0
}

// nameHeader returns the title of the name column.
func nameHeader(options Options) string {
	if options.NameHeader != "" {
		return options.NameHeader
	}

	return "Name"
}

// shownColumns returns the kind's columns for the selected layout.
func shownColumns(descriptor resource.Descriptor, options Options) []resource.Column {
	shown := make([]resource.Column, 0, len(descriptor.Columns))

	for _, column := range descriptor.Columns {
		if !column.Wide || options.Wide {
			shown = append(shown, column)
		}
	}

	return shown
}

// row renders one object.
func row(descriptor resource.Descriptor, manifest api.Manifest, shown []resource.Column, options Options) []table.Cell {
	cells := []table.Cell{table.Text(manifest.Metadata.Name)}

	for _, column := range shown {
		cells = append(cells, columnCell(manifest, column, options))
	}

	if len(descriptor.Columns) == 0 {
		cells = append(cells, table.Toned(strconv.Itoa(fieldCount(descriptor, manifest)), theme.ToneMuted))
	}

	if options.Descriptions != nil {
		// A key without a description gets an empty cell: a placeholder
		// would read as "this setting has no value".
		cells = append(cells, table.Toned(options.Descriptions[manifest.Metadata.Name], theme.ToneMuted))
	}

	if options.Wide {
		cells = append(cells, table.Toned(manifest.Metadata.ID, theme.ToneMuted))
	}

	return cells
}

// fieldCount counts an object's fields without the one that names it.
func fieldCount(descriptor resource.Descriptor, manifest api.Manifest) int {
	count := len(manifest.Spec)
	if _, named := manifest.Spec[descriptor.NameField]; named {
		count--
	}

	return count
}

// columnCell renders the value of one column, falling back to the column's
// alternate paths. Only the primary path holds references. A path is looked
// up in the spec first and then in the status, where the controller's own
// fields live.
func columnCell(manifest api.Manifest, column resource.Column, options Options) table.Cell {
	if value, present := lookupAny(manifest, column.Path); present {
		if joined, joinable := lookupAny(manifest, column.Join); column.Join != "" && joinable {
			return table.Text(Compact(value) + column.Separator + Compact(joined))
		}

		// When the referenced kind could not be listed at all, the raw
		// identifiers are better than a column of "unknown".
		_, resolved := options.References[column.Reference]

		return cell(value, column, referenceNames(column, options), options.Wide || !resolved)
	}

	for _, alternate := range column.Alternates {
		if value, present := lookupAny(manifest, alternate); present {
			return cell(value, column, nil, options.Wide)
		}
	}

	return placeholder()
}

// lookupAny returns the non-nil value at a path of the spec or the status.
func lookupAny(manifest api.Manifest, path string) (any, bool) {
	if value, present := Lookup(manifest.Spec, path); present && value != nil {
		return value, true
	}

	if value, present := Lookup(manifest.Status, path); present && value != nil {
		return value, true
	}

	return nil, false
}

// referenceNames returns the identifier-to-name table of a reference column.
// A reference column without a table still gets an empty one, so that its
// identifiers render receded instead of as plain values.
func referenceNames(column resource.Column, options Options) map[string]string {
	if column.Reference == "" {
		return nil
	}

	if names, resolved := options.References[column.Reference]; resolved {
		return names
	}

	return map[string]string{}
}
