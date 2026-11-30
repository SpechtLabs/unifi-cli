package shell

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// columnGap is the number of blanks between two columns of plain output.
const columnGap = 2

// PlainRenderer renders blocks as plain text without styling: the output
// of scripts and the fallback when no themed renderer is set. It ignores
// the width and never truncates.
type PlainRenderer struct{}

var _ Renderer = PlainRenderer{}

// Render implements Renderer.
func (renderer PlainRenderer) Render(blocks []Block, _ int) string {
	parts := make([]string, 0, len(blocks))

	for _, block := range blocks {
		if rendered := renderer.block(block); rendered != "" {
			parts = append(parts, rendered)
		}
	}

	return strings.Join(parts, "\n")
}

// block renders one block.
func (renderer PlainRenderer) block(block Block) string {
	switch typed := block.(type) {
	case Text:
		return withTitle(typed.Title, typed.Body)
	case Table:
		return withTitle(typed.Title, plainTable(typed))
	case Objects:
		return plainTable(objectTable(typed))
	case Pairs:
		return withTitle(typed.Title, plainPairs(typed))
	case Notice:
		return plainNotice(typed)
	case Faceplate:
		return strings.TrimSpace(typed.Title + "  " + typed.Subtitle)
	case Tree:
		return withTitle(typed.Title, plainTree(typed))
	case Diff:
		return withTitle(typed.Title, plainDiff(typed))
	case HelpList:
		return withTitle(typed.Title, plainHelp(typed))
	case Marker:
		return plainMarker(typed)
	}

	return ""
}

// withTitle puts a title line above a body.
func withTitle(title, body string) string {
	if title == "" {
		return body
	}

	if body == "" {
		return title
	}

	return title + "\n" + body
}

// pad right-pads or left-pads a text to a width in characters.
func pad(text string, width int, right bool) string {
	gap := strings.Repeat(" ", max(0, width-utf8.RuneCountInString(text)))
	if right {
		return gap + text
	}

	return text + gap
}

// plainTable renders a table with aligned columns.
func plainTable(table Table) string {
	if len(table.Rows) == 0 {
		return table.Empty
	}

	widths := plainWidths(table)

	header := make([]string, 0, len(table.Columns))
	for index, column := range table.Columns {
		header = append(header, pad(strings.ToUpper(column.Header), widths[index], column.Right))
	}

	lines := []string{strings.TrimRight(strings.Join(header, strings.Repeat(" ", columnGap)), " ")}

	for _, row := range table.Rows {
		cells := make([]string, 0, len(row))

		for index, cell := range row {
			if index < len(widths) {
				cells = append(cells, pad(cell.Text, widths[index], table.Columns[index].Right))
			}
		}

		lines = append(lines, strings.TrimRight(strings.Join(cells, strings.Repeat(" ", columnGap)), " "))
	}

	if table.Footer != "" {
		lines = append(lines, table.Footer)
	}

	return strings.Join(lines, "\n")
}

// objectTable lists objects with the columns of their kind.
func objectTable(objects Objects) Table {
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
			row = append(row, columnCell(leaves, column, objects.References[column.Reference]))
		}

		rows = append(rows, row)
	}

	return Table{
		Columns: columns,
		Rows:    rows,
		Empty:   ObjectsEmpty(objects),
		Footer:  ObjectsFooter(objects),
	}
}

// ObjectsEmpty returns the sentence shown instead of an empty object list.
func ObjectsEmpty(objects Objects) string {
	return fmt.Sprintf("The site has no %s.", objects.Descriptor.HumanPlural())
}

// ObjectsFooter returns the summary line below an object list.
func ObjectsFooter(objects Objects) string {
	return fmt.Sprintf("%d %s", len(objects.Manifests), objects.Descriptor.HumanPlural())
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
		return plain(orPlaceholder(typed))
	case float64:
		return plain(strconv.FormatFloat(typed, 'f', -1, 64))
	case []any:
		return plain(strconv.Itoa(len(typed)))
	}

	return plain(fmt.Sprint(value))
}

// plainWidths returns the width of every column of a table.
func plainWidths(table Table) []int {
	widths := make([]int, len(table.Columns))
	for index, column := range table.Columns {
		widths[index] = utf8.RuneCountInString(column.Header)
	}

	for _, row := range table.Rows {
		for index, cell := range row {
			if index < len(widths) {
				widths[index] = max(widths[index], utf8.RuneCountInString(cell.Text))
			}
		}
	}

	return widths
}

// plainPairs renders a description list with aligned values.
func plainPairs(pairs Pairs) string {
	width := 0
	for _, item := range pairs.Items {
		width = max(width, utf8.RuneCountInString(item.Label))
	}

	lines := make([]string, 0, len(pairs.Items))
	for _, item := range pairs.Items {
		lines = append(lines, "  "+pad(item.Label, width, false)+strings.Repeat(" ", columnGap)+item.Value)
	}

	return strings.Join(lines, "\n")
}

// plainNotice renders a notice; errors get the percent sign of a network
// operating system.
func plainNotice(notice Notice) string {
	lines := make([]string, 0, len(notice.Hints)+1)

	if notice.Kind == NoticeError {
		lines = append(lines, "% "+notice.Message)
	} else {
		lines = append(lines, notice.Message)
	}

	for _, hint := range notice.Hints {
		lines = append(lines, "  - "+hint)
	}

	return strings.Join(lines, "\n")
}

// plainTree renders a tree by indentation.
func plainTree(tree Tree) string {
	if len(tree.Roots) == 0 {
		return tree.Empty
	}

	lines := []string{}
	for _, root := range tree.Roots {
		lines = plainTreeNode(lines, root, 0)
	}

	return strings.Join(lines, "\n")
}

// plainTreeNode appends a node and its children.
func plainTreeNode(lines []string, node TreeNode, depth int) []string {
	line := strings.Repeat("  ", depth) + node.Label
	if node.Suffix != "" {
		line += "  " + node.Suffix
	}

	lines = append(lines, line)

	for _, child := range node.Children {
		lines = plainTreeNode(lines, child, depth+1)
	}

	return lines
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
		before = formatValue(change.Old)
	}

	if change.New != nil {
		after = formatValue(change.New)
	}

	return before, after
}

// plainDiff renders staged changes, one per line.
func plainDiff(diff Diff) string {
	if len(diff.Changes) == 0 {
		return diff.Empty
	}

	lines := make([]string, 0, len(diff.Changes))

	for _, change := range diff.Changes {
		before, after := DiffValues(change)

		switch DiffSign(change) {
		case "+":
			lines = append(lines, fmt.Sprintf("  + %s: %s", change.Path, after))
		case "-":
			lines = append(lines, fmt.Sprintf("  - %s: %s", change.Path, before))
		default:
			lines = append(lines, fmt.Sprintf("  ~ %s: %s -> %s", change.Path, before, after))
		}
	}

	return strings.Join(lines, "\n")
}

// plainHelp renders a help listing in two columns.
func plainHelp(help HelpList) string {
	width := 0
	for _, entry := range help.Entries {
		width = max(width, utf8.RuneCountInString(entry.Text))
	}

	lines := make([]string, 0, len(help.Entries))
	for _, entry := range help.Entries {
		lines = append(lines, strings.TrimRight("  "+pad(entry.Text, width, false)+strings.Repeat(" ", columnGap)+entry.Description, " "))
	}

	return strings.Join(lines, "\n")
}

// plainMarker renders the caret below the offending word and the complaint.
func plainMarker(marker Marker) string {
	lines := make([]string, 0, len(marker.Hints)+2)
	lines = append(lines, strings.Repeat(" ", marker.Indent+marker.Position)+"^", marker.Message)

	for _, hint := range marker.Hints {
		lines = append(lines, "  - "+hint)
	}

	return strings.Join(lines, "\n")
}
