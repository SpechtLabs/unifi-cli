// Package plain renders the shell's output as plain text without styling:
// the output of tests and of front ends that have no theme. Widths are
// measured in terminal cells, so names with wide characters stay aligned.
//
//	plain.go  the Renderer
package plain

import (
	"fmt"
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/shell"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// columnGap is the number of blanks between two columns of plain output.
const columnGap = 2

// Renderer renders blocks as plain text without styling. It ignores the
// width and never truncates.
type Renderer struct{}

var _ shell.Renderer = Renderer{}

// Render implements Renderer.
func (renderer Renderer) Render(blocks []shell.Block, _ int) string {
	parts := make([]string, 0, len(blocks))

	for _, block := range blocks {
		if rendered := renderer.block(block); rendered != "" {
			parts = append(parts, rendered)
		}
	}

	return strings.Join(parts, "\n")
}

// block renders one block.
func (renderer Renderer) block(block shell.Block) string {
	switch typed := block.(type) {
	case shell.Text:
		return withTitle(typed.Title, typed.Body)
	case shell.Table:
		return withTitle(typed.Title, plainTable(typed))
	case shell.Objects:
		return plainTable(shell.ObjectTable(typed))
	case shell.Pairs:
		return withTitle(typed.Title, plainPairs(typed))
	case shell.Notice:
		return plainNotice(typed)
	case shell.Faceplate:
		return strings.TrimSpace(typed.Title + "  " + typed.Subtitle)
	case shell.Tree:
		return withTitle(typed.Title, plainTree(typed))
	case shell.Diff:
		return withTitle(typed.Title, plainDiff(typed))
	case shell.HelpList:
		return withTitle(typed.Title, plainHelp(typed))
	case shell.Marker:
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
	gap := strings.Repeat(" ", max(0, width-format.Width(text)))
	if right {
		return gap + text
	}

	return text + gap
}

// plainTable renders a table with aligned columns.
func plainTable(table shell.Table) string {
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

// plainWidths returns the width of every column of a table.
func plainWidths(table shell.Table) []int {
	widths := make([]int, len(table.Columns))
	for index, column := range table.Columns {
		widths[index] = format.Width(column.Header)
	}

	for _, row := range table.Rows {
		for index, cell := range row {
			if index < len(widths) {
				widths[index] = max(widths[index], format.Width(cell.Text))
			}
		}
	}

	return widths
}

// plainPairs renders a description list with aligned values.
func plainPairs(pairs shell.Pairs) string {
	width := 0
	for _, item := range pairs.Items {
		width = max(width, format.Width(item.Label))
	}

	lines := make([]string, 0, len(pairs.Items))
	for _, item := range pairs.Items {
		lines = append(lines, "  "+pad(item.Label, width, false)+strings.Repeat(" ", columnGap)+item.Value)
	}

	return strings.Join(lines, "\n")
}

// plainNotice renders a notice; errors get the percent sign of a network
// operating system.
func plainNotice(notice shell.Notice) string {
	lines := make([]string, 0, len(notice.Hints)+1)

	if notice.Kind == shell.NoticeError {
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
func plainTree(tree shell.Tree) string {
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
func plainTreeNode(lines []string, node shell.TreeNode, depth int) []string {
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

// plainDiff renders staged changes, one per line.
func plainDiff(diff shell.Diff) string {
	if len(diff.Changes) == 0 {
		return diff.Empty
	}

	lines := make([]string, 0, len(diff.Changes))

	for _, change := range diff.Changes {
		before, after := shell.DiffValues(change)

		switch shell.DiffSign(change) {
		case "+":
			lines = append(lines, fmt.Sprintf("  + %s: %s", change.Path, after))
		case "-":
			lines = append(lines, fmt.Sprintf("  - %s: %s", change.Path, before))
		default:
			lines = append(lines, fmt.Sprintf("  ~ %s: %s -> %s%s", change.Path, before, after, shell.DiffNote(change)))
		}
	}

	return strings.Join(lines, "\n")
}

// plainHelp renders a help listing in two columns.
func plainHelp(help shell.HelpList) string {
	width := 0
	for _, entry := range help.Entries {
		width = max(width, format.Width(entry.Text))
	}

	lines := make([]string, 0, len(help.Entries))
	for _, entry := range help.Entries {
		lines = append(lines, strings.TrimRight("  "+pad(entry.Text, width, false)+strings.Repeat(" ", columnGap)+entry.Description, " "))
	}

	return strings.Join(lines, "\n")
}

// plainMarker renders the caret below the offending word and the complaint.
func plainMarker(marker shell.Marker) string {
	lines := make([]string, 0, len(marker.Hints)+2)
	lines = append(lines, strings.Repeat(" ", marker.Indent+marker.Position)+"^", marker.Message)

	for _, hint := range marker.Hints {
		lines = append(lines, "  - "+hint)
	}

	return strings.Join(lines, "\n")
}
