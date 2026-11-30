package shell

import (
	"fmt"
	"strconv"

	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// ObjectTable lists objects as a table with the columns of their kind. It
// is what a renderer without a view of its own draws for Objects, and what
// text filters match records by.
func ObjectTable(objects Objects) Table {
	columns := []Column{{Header: labelName, Flex: true}}
	shown := []resource.Column{}

	for _, column := range objects.Descriptor.Columns {
		if column.Wide {
			continue
		}

		columns = append(columns, Column{Header: column.Header, Flex: true})
		shown = append(shown, column)
	}

	rows := make([][]Cell, 0, len(objects.Manifests))

	for _, current := range objects.Manifests {
		leaves := fields(current.Spec).flatten("")

		row := make([]Cell, 0, len(shown)+1)
		row = append(row, plain(current.Metadata.Name))

		for _, column := range shown {
			cell := columnCell(leaves, column, objects.References[column.Reference])

			// Enumerations read in words, as in `unifi <kind> get`; `| json`
			// keeps the API's spelling.
			cell.Text = objects.Descriptor.Label(cell.Text)

			row = append(row, cell)
		}

		rows = append(rows, row)
	}

	return Table{
		Columns: columns,
		Rows:    rows,
		Empty:   ObjectsEmpty(objects),
	}
}

// ObjectsEmpty returns the sentence shown instead of an empty object list.
func ObjectsEmpty(objects Objects) string {
	return fmt.Sprintf("The site has no %s.", objects.Descriptor.HumanPlural())
}

// columnCell renders one column of an object: the first of its paths that
// holds a value, joined with the column's second value, with identifiers
// replaced by the names they refer to.
func columnCell(leaves map[string]any, column resource.Column, names map[string]string) Cell {
	var value any

	for _, path := range append([]string{column.Path}, column.Alternates...) {
		if value = leaves[path]; value != nil {
			break
		}
	}

	cell := valueCell(value)

	if name, known := names[cell.Text]; known {
		cell.Text = name
	}

	if joined := leaves[column.Join]; value != nil && column.Join != "" && joined != nil {
		cell.Text += column.Separator + valueCell(joined).Text
	}

	return cell
}

// valueCell renders one field of an object; nil renders as the
// placeholder.
func valueCell(value any) Cell {
	if value == nil {
		return toned(format.Placeholder, ToneMuted)
	}

	switch typed := value.(type) {
	case bool:
		if typed {
			return toned("yes", ToneGood)
		}

		return toned("no", ToneMuted)
	case string:
		return plain(format.OrPlaceholder(typed))
	case float64:
		return plain(strconv.FormatFloat(typed, 'f', -1, 64))
	case []any:
		return plain(strconv.Itoa(len(typed)))
	}

	return plain(fmt.Sprint(value))
}

// DiffSign returns the sign of a change: "+" for an added field, "-" for a
// removed one, "~" for a changed one.
func DiffSign(change Change) string {
	switch {
	case change.Old == nil && change.New != nil:
		return "+"
	case change.New == nil:
		return "-"
	}

	return "~"
}

// DiffValues returns the old and the new value of a change as they would be
// typed. A side that does not exist is empty.
func DiffValues(change Change) (before, after string) {
	if change.Old != nil {
		before = diffValue(change, change.Old)
	}

	if change.New != nil {
		after = diffValue(change, change.New)
	}

	return before, after
}

// DiffNote returns what a renderer appends to a changed secret: both sides
// read the same once redacted, so the note says that the value differs.
func DiffNote(change Change) string {
	if change.Secret && change.Old != nil && change.New != nil {
		return " (changed)"
	}

	return ""
}

// diffValue renders one side of a change. The redaction marker of a secret
// is shown as it is, not as a quoted text someone could have typed.
func diffValue(change Change, value any) string {
	if change.Secret && value == manifest.Redacted {
		return manifest.Redacted
	}

	return formatValue(value)
}
