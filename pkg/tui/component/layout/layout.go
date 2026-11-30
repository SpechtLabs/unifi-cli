// Package layout composes pre-rendered blocks into screens: side-by-side
// columns sized by ratios, stacked rows, equal-height normalization, and
// responsive grids that wrap panels to the terminal width.
//
// The planning helpers (Split, GridColumns, CellWidth) tell a view how wide
// to render each block; the composing helpers (Columns, Rows, Grid, Flow)
// join the rendered blocks. Composing helpers never exceed the width they
// are given: lines that are too wide are truncated.
package layout

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// Height returns the number of lines of a rendered block. The empty block
// has no lines.
func Height(block string) int {
	if block == "" {
		return 0
	}

	return strings.Count(block, "\n") + 1
}

// Width returns the width of the widest line of a rendered block.
func Width(block string) int {
	return format.BlockWidth(block)
}

// Split divides width into one column per ratio with gap cells between
// two columns, proportionally to the ratios. Leftover cells go to the
// first columns, so the widths always sum to the width less the gaps. No
// ratios yield nil; ratios of zero or less count as one.
func Split(width, gap int, ratios []int) []int {
	if len(ratios) == 0 {
		return nil
	}

	room := max(0, width-gap*(len(ratios)-1))
	sum := 0

	for _, ratio := range ratios {
		sum += max(1, ratio)
	}

	widths := make([]int, len(ratios))
	used := 0

	for index, ratio := range ratios {
		widths[index] = room * max(1, ratio) / sum
		used += widths[index]
	}

	for index := 0; used < room; index = (index + 1) % len(widths) {
		widths[index]++
		used++
	}

	return widths
}

// Box pads or truncates a block to exactly width cells and, when height is
// positive, to exactly height lines. Blocks that are composed side by side
// must be boxes.
func Box(block string, width, height int) string {
	lines := []string{}
	if block != "" {
		lines = strings.Split(block, "\n")
	}

	if height > 0 {
		lines = lines[:min(len(lines), height)]

		for len(lines) < height {
			lines = append(lines, "")
		}
	}

	for index, line := range lines {
		lines[index] = format.Fit(line, max(0, width), "")
	}

	return strings.Join(lines, "\n")
}

// EqualHeight pads every block with blank lines to the height of the
// tallest, keeping each block's own width.
func EqualHeight(blocks ...string) []string {
	tallest := 0
	for _, block := range blocks {
		tallest = max(tallest, Height(block))
	}

	equal := make([]string, 0, len(blocks))
	for _, block := range blocks {
		equal = append(equal, Box(block, Width(block), tallest))
	}

	return equal
}

// Columns places blocks side by side in columns sized by Split, with gap
// cells between two columns. Every block is boxed to its column, and the
// columns to the height of the tallest block. Nil ratios make equal
// columns; blocks beyond the ratios are ignored and missing blocks leave
// their column blank.
func Columns(width, gap int, ratios []int, blocks ...string) string {
	if ratios == nil {
		ratios = make([]int, len(blocks))
	}

	widths := Split(width, gap, ratios)
	if len(widths) == 0 {
		return ""
	}

	tallest := 0
	for index := range min(len(blocks), len(widths)) {
		tallest = max(tallest, Height(blocks[index]))
	}

	boxes := make([]string, 0, len(widths))

	for index, columnWidth := range widths {
		block := ""
		if index < len(blocks) {
			block = blocks[index]
		}

		boxes = append(boxes, Box(block, columnWidth, max(1, tallest)))
	}

	return format.Clamp(join(boxes, gap), width, "")
}

// join places boxes of equal height side by side.
func join(boxes []string, gap int) string {
	if len(boxes) == 0 {
		return ""
	}

	split := make([][]string, 0, len(boxes))
	for _, box := range boxes {
		split = append(split, strings.Split(box, "\n"))
	}

	lines := make([]string, 0, len(split[0]))
	spacer := strings.Repeat(" ", max(0, gap))

	for row := range split[0] {
		parts := make([]string, 0, len(split))

		for _, column := range split {
			if row < len(column) {
				parts = append(parts, column[row])
			}
		}

		lines = append(lines, strings.Join(parts, spacer))
	}

	return strings.Join(lines, "\n")
}

// Rows stacks blocks with gap blank lines between two blocks. Empty blocks
// are skipped.
func Rows(gap int, blocks ...string) string {
	kept := make([]string, 0, len(blocks))

	for _, block := range blocks {
		if block != "" {
			kept = append(kept, block)
		}
	}

	return strings.Join(kept, strings.Repeat("\n", max(0, gap)+1))
}

// GridColumns returns how many columns of at least minWidth cells, with
// gap cells between two columns, fit into width: at least one, at most
// count.
func GridColumns(width, gap, minWidth, count int) int {
	if count <= 0 {
		return 0
	}

	columns := 1
	if minWidth+gap > 0 {
		columns = (width + gap) / (minWidth + gap)
	}

	return max(1, min(columns, count))
}

// CellWidth returns the width of each of columns equal grid cells in
// width, so a view can render its panels to fit before composing them with
// Grid.
func CellWidth(width, gap, columns int) int {
	if columns <= 0 {
		return 0
	}

	return max(0, (width-gap*(columns-1))/columns)
}

// Grid arranges blocks into rows of columns equal cells of CellWidth, with
// gap cells between two columns and gap/2 blank lines between two rows.
// Every row is as tall as its tallest block.
func Grid(width, gap, columns int, blocks ...string) string {
	if columns <= 0 || len(blocks) == 0 {
		return ""
	}

	cellWidth := CellWidth(width, gap, columns)
	rows := make([]string, 0, (len(blocks)+columns-1)/columns)

	for start := 0; start < len(blocks); start += columns {
		row := blocks[start:min(start+columns, len(blocks))]

		tallest := 0
		for _, block := range row {
			tallest = max(tallest, Height(block))
		}

		boxes := make([]string, 0, len(row))
		for _, block := range row {
			boxes = append(boxes, Box(block, cellWidth, max(1, tallest)))
		}

		rows = append(rows, join(boxes, gap))
	}

	return format.Clamp(Rows(gap/2, rows...), width, "")
}

// Flow places blocks side by side at their own widths, wrapping to a new
// row whenever the next block would exceed width, with gap cells between
// two blocks and gap/2 blank lines between two rows. A width of zero or
// less never wraps.
func Flow(width, gap int, blocks ...string) string {
	rows := []string{}
	current := []string{}
	used := 0

	flush := func() {
		if len(current) > 0 {
			rows = append(rows, join(EqualHeight(current...), gap))
		}

		current, used = nil, 0
	}

	for _, block := range blocks {
		if block == "" {
			continue
		}

		blockWidth := Width(block)
		if width > 0 && len(current) > 0 && used+gap+blockWidth > width {
			flush()
		}

		if len(current) > 0 {
			used += gap
		}

		current = append(current, block)
		used += blockWidth
	}

	flush()

	return format.Clamp(Rows(gap/2, rows...), width, "")
}

// Center pads every line of a block so the block sits in the middle of
// width cells. Blocks wider than width are returned unchanged.
func Center(block string, width int) string {
	margin := (width - Width(block)) / 2
	if margin <= 0 {
		return block
	}

	lines := strings.Split(block, "\n")
	for index, line := range lines {
		if ansi.StringWidth(line) > 0 {
			lines[index] = strings.Repeat(" ", margin) + line
		}
	}

	return strings.Join(lines, "\n")
}
