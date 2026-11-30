// Package table renders borderless, kubectl-style tables: a muted heading
// row, left- or right-aligned columns, toned cells, and, when the terminal is
// too narrow, truncation of the flexible columns and then removal of the
// least important ones.
//
//	table.go    the Table and its rendering
//	options.go  the functional options
package table

import (
	"math"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// gap is the number of spaces between two columns.
const gap = 2

// minFlexWidth is the narrowest a flexible column may be truncated to.
const minFlexWidth = 8

// Whole is the MinWidth of a flexible column that is shown in full for as
// long as a less important column can be left out instead.
const Whole = math.MaxInt

// Align is the horizontal alignment of a column.
type Align int

const (
	// Left aligns text to the left edge, the default.
	Left Align = iota

	// Right aligns text to the right edge, for numbers.
	Right
)

// Column describes one column.
type Column struct {
	// Header is the column title. It is rendered in upper case.
	Header string

	// Align is the horizontal alignment.
	Align Align

	// Flex marks a column that may be truncated when the table is wider
	// than the available width.
	Flex bool

	// MinWidth is the narrowest a flexible column is truncated to before
	// columns are left out instead, see Priority. Zero or less means the
	// default of 8 cells; a column whose content is narrower is never
	// padded up to it. Whole keeps the column untruncated for as long as
	// anything can be left out. Once only columns that have to stay are
	// left and the table still does not fit, the minimum no longer holds.
	MinWidth int

	// Priority ranks a column that may be left out. When the table is
	// still wider than the available width after truncating the flexible
	// columns, the columns with the lowest priority above zero are dropped
	// first, all of one priority together. Zero, the default, marks a
	// column that always stays.
	Priority int
}

// Cell is one cell: text in a tone.
type Cell struct {
	// Text is the cell's content. It must not contain styling.
	Text string

	// Tone colors the text. The zero value renders as plain text.
	Tone theme.Tone
}

// Text returns a plain cell.
func Text(text string) Cell {
	return Cell{Text: text, Tone: theme.ToneText}
}

// Toned returns a cell in a tone.
func Toned(text string, tone theme.Tone) Cell {
	return Cell{Text: text, Tone: tone}
}

// Table is a table ready to render.
type Table struct {
	theme   theme.Theme
	options options

	// relaxed lifts the minimum widths of the flexible columns, for the
	// last attempt to fit a table nothing can be left out of any more.
	relaxed bool
}

// New returns a table styled by a theme.
func New(tableTheme theme.Theme, optionFunctions ...Option) Table {
	return Table{theme: tableTheme, options: resolveOptions(optionFunctions)}
}

// Render lays the table out for a terminal of the given width. A width of
// zero or less means unlimited. A table that does not fit loses its least
// important columns, see Column.Priority, unless WithEveryColumn keeps them;
// when only columns that have to stay are left, it is rendered wider than the
// width.
func (table Table) Render(width int) string {
	if len(table.options.rows) == 0 && table.options.empty != "" {
		return table.theme.Style(theme.ToneMuted).Render(table.options.empty)
	}

	rendered := table.render(width)

	for width > 0 && !table.options.keepAll && format.BlockWidth(rendered) > width {
		narrowed, dropped := table.withoutLeastImportant()
		if !dropped {
			break
		}

		table = narrowed
		rendered = table.render(width)
	}

	// Nothing more can be left out. What still does not fit is cut where
	// it hurts least: the flexible columns give up their minimum widths.
	if width > 0 && format.BlockWidth(rendered) > width {
		table.relaxed = true
		rendered = table.render(width)
	}

	return rendered
}

// Hidden returns how many columns Render leaves out at the given width, so
// that a caller can tell its user that there is more to see.
func (table Table) Hidden(width int) int {
	if width <= 0 || table.options.keepAll || (len(table.options.rows) == 0 && table.options.empty != "") {
		return 0
	}

	all := len(table.options.columns)

	for format.BlockWidth(table.render(width)) > width {
		narrowed, dropped := table.withoutLeastImportant()
		if !dropped {
			break
		}

		table = narrowed
	}

	return all - len(table.options.columns)
}

// withoutLeastImportant returns the table without the columns of the lowest
// priority. It reports false when only columns that always stay are left.
func (table Table) withoutLeastImportant() (Table, bool) {
	lowest := table.lowestPriority()
	if lowest == 0 {
		return table, false
	}

	narrowed := table
	narrowed.options.columns = make([]Column, 0, len(table.options.columns))
	narrowed.options.rows = make([][]Cell, 0, len(table.options.rows))

	for _, column := range table.options.columns {
		if column.Priority != lowest {
			narrowed.options.columns = append(narrowed.options.columns, column)
		}
	}

	for _, row := range table.options.rows {
		narrowed.options.rows = append(narrowed.options.rows, table.cellsWithout(row, lowest))
	}

	return narrowed, true
}

// lowestPriority returns the lowest priority above zero among the columns,
// or zero when every column always stays.
func (table Table) lowestPriority() int {
	lowest := 0

	for _, column := range table.options.columns {
		if column.Priority > 0 && (lowest == 0 || column.Priority < lowest) {
			lowest = column.Priority
		}
	}

	return lowest
}

// cellsWithout returns the cells of a row that are not in a column of the
// given priority. Cells beyond the last column are kept as they are.
func (table Table) cellsWithout(row []Cell, priority int) []Cell {
	cells := make([]Cell, 0, len(row))

	for index, cell := range row {
		if index >= len(table.options.columns) || table.options.columns[index].Priority != priority {
			cells = append(cells, cell)
		}
	}

	return cells
}

// render lays out every column of the table, truncating the flexible ones.
func (table Table) render(width int) string {
	widths := table.widths(width)
	lines := make([]string, 0, len(table.options.rows)+1)

	if !table.options.hideHeader {
		headers := make([]Cell, 0, len(table.options.columns))
		for _, column := range table.options.columns {
			headers = append(headers, Cell{Text: strings.ToUpper(column.Header)})
		}

		lines = append(lines, table.line(headers, widths, table.theme.Heading(), true))
	}

	for _, row := range table.options.rows {
		lines = append(lines, table.line(row, widths, lipgloss.NewStyle(), false))
	}

	return strings.Join(lines, "\n")
}

// line renders one row. Heading rows use base for every cell; data rows
// derive each cell's style from its tone.
func (table Table) line(cells []Cell, widths []int, base lipgloss.Style, heading bool) string {
	parts := make([]string, 0, len(widths))

	for index, cellWidth := range widths {
		cell := Cell{}
		if index < len(cells) {
			cell = cells[index]
		}

		style := base
		if !heading {
			style = table.theme.Style(cell.Tone)
		}

		text := ansi.Truncate(cell.Text, cellWidth, table.theme.Glyphs.Ellipsis)
		padding := strings.Repeat(" ", max(0, cellWidth-ansi.StringWidth(text)))
		last := index == len(widths)-1

		switch {
		case table.options.columns[index].Align == Right:
			parts = append(parts, padding+style.Render(text))
		case last:
			parts = append(parts, style.Render(text))
		default:
			parts = append(parts, style.Render(text)+padding)
		}
	}

	return strings.Join(parts, strings.Repeat(" ", gap))
}

// widths computes each column's width: its widest cell, then shrunk across
// the flexible columns until the table fits.
func (table Table) widths(available int) []int {
	widths := table.natural()
	if available <= 0 {
		return widths
	}

	for total(widths) > available {
		widest := table.widestFlex(widths)
		if widest < 0 {
			break
		}

		widths[widest]--
	}

	return widths
}

// natural returns each column's width without a limit: that of its header
// and its widest cell.
func (table Table) natural() []int {
	widths := make([]int, len(table.options.columns))

	for index, column := range table.options.columns {
		if !table.options.hideHeader {
			widths[index] = ansi.StringWidth(column.Header)
		}
	}

	for _, row := range table.options.rows {
		for index := range min(len(widths), len(row)) {
			widths[index] = max(widths[index], ansi.StringWidth(row[index].Text))
		}
	}

	return widths
}

// widestFlex returns the index of the widest flexible column that may
// still shrink, or -1 when there is none.
func (table Table) widestFlex(widths []int) int {
	widest := -1

	for index, column := range table.options.columns {
		minimum := max(minFlexWidth, column.MinWidth)
		if table.relaxed {
			minimum = minFlexWidth
		}

		if column.Flex && widths[index] > minimum && (widest < 0 || widths[index] > widths[widest]) {
			widest = index
		}
	}

	return widest
}

// total returns the rendered width of a table with the given column widths.
func total(widths []int) int {
	sum := gap * max(0, len(widths)-1)
	for _, width := range widths {
		sum += width
	}

	return sum
}
