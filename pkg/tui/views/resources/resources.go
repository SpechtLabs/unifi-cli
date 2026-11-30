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
	"strings"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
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

	// Location is the time zone timestamps are shown in. Nil keeps each
	// timestamp's own.
	Location *time.Location

	// Descriptions holds a short explanation per object name. When set, the
	// table gains a description column.
	Descriptions map[string]string
}

// List renders the objects of a kind as a table: the name, the kind's
// columns and, with Wide, its wide columns and the ID.
func List(listTheme theme.Theme, descriptor resource.Descriptor, manifests []api.Manifest, width int, options Options) string {
	return ListTable(listTheme, descriptor, manifests, options).Render(width)
}

// The priorities of the columns that may be left out when a wide table does
// not fit the terminal: the ID goes first, then the wide columns from the
// last to the first. The name and the kind's own columns always stay.
const (
	priorityID   = 1
	priorityWide = 10
)

// ListTable builds the table of List, for callers that fit it to where the
// output goes themselves.
func ListTable(listTheme theme.Theme, descriptor resource.Descriptor, manifests []api.Manifest, options Options) table.Table {
	shown := shownColumns(descriptor, options)

	columns := []table.Column{{Header: nameHeader(options), Flex: true}}

	for index, column := range shown {
		tableColumn := table.Column{Header: column.Header, Flex: column.Reference != ""}
		if numeric(manifests, column) {
			tableColumn.Align = table.Right
		}

		if column.Wide {
			tableColumn.Priority = priorityWide + len(shown) - index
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
		columns = append(columns, table.Column{Header: "ID", Priority: priorityID})
	}

	rows := make([][]table.Cell, 0, len(manifests))
	for _, manifest := range manifests {
		rows = append(rows, row(descriptor, manifest, shown, options))
	}

	return table.New(listTheme,
		table.WithColumns(columns...),
		table.WithRows(rows...),
		table.WithEmptyMessage("No "+descriptor.HumanPlural()+" found."),
	)
}

// numeric reports whether a column holds numbers and nothing else, in which
// case it is right-aligned so that the digits line up.
func numeric(manifests []api.Manifest, column resource.Column) bool {
	if column.Join != "" || column.Reference != "" || column.Format != "" {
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
		cells = append(cells, columnCell(descriptor, manifest, column, options))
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
func columnCell(descriptor resource.Descriptor, manifest api.Manifest, column resource.Column, options Options) table.Cell {
	if value, present := lookupAny(manifest, column.Path); present {
		if joined, joinable := lookupAny(manifest, column.Join); column.Join != "" && joinable {
			return table.Text(Compact(value) + column.Separator + Compact(joined))
		}

		// When the referenced kind could not be listed at all, the raw
		// identifiers are better than a column of "unknown".
		_, resolved := options.References[column.Reference]

		return labeled(descriptor, formatted(value, column), cell(value, column, referenceNames(column, options), options.Wide || !resolved))
	}

	for _, alternate := range column.Alternates {
		if value, present := lookupAny(manifest, alternate); present {
			return labeled(descriptor, formatted(value, column), cell(value, column, nil, options.Wide))
		}
	}

	return placeholder()
}

// formatted returns a value as the column's format reads it, or "" when the
// column has no format or the value does not fit it.
func formatted(value any, column resource.Column) string {
	switch column.Format {
	case resource.FormatMinutes:
		if minutes, isNumber := wholeNumber(value); isNumber {
			return format.Duration(time.Duration(minutes) * time.Minute)
		}
	case resource.FormatCode:
		if code, isText := value.(string); isText && len(code) > codeGroup {
			return grouped(code)
		}
	}

	return ""
}

// codeGroup is how many characters of a code are read as one group.
const codeGroup = 5

// grouped splits a code into groups, as in "12345-67890".
func grouped(code string) string {
	groups := []string{}

	for start := 0; start < len(code); start += codeGroup {
		groups = append(groups, code[start:min(start+codeGroup, len(code))])
	}

	return strings.Join(groups, "-")
}

// wholeNumber returns a spec value as a whole number.
func wholeNumber(value any) (int64, bool) {
	switch typed := value.(type) {
	case int:
		return int64(typed), true
	case int64:
		return typed, true
	case float64:
		return int64(typed), typed == float64(int64(typed))
	}

	return 0, false
}

// labeled returns a cell with the text people use for it: the column's
// format when it has one, else the kind's label for an enumeration value.
// The tone stays the one of the value itself.
func labeled(descriptor resource.Descriptor, formattedText string, rendered table.Cell) table.Cell {
	if formattedText != "" {
		rendered.Text = formattedText
		return rendered
	}

	rendered.Text = descriptor.Label(rendered.Text)

	return rendered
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
