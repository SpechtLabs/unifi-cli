// Package heatmap renders a grid of cells shaded by value, with row and
// column labels: the "air view" of channel utilization per access point.
// Values run from 0 to 100; both the shade glyph and the color follow the
// value, so the grid stays readable without color.
//
//	heatmap.go  the Heatmap and its rendering
//	options.go  the functional options
package heatmap

import (
	"image/color"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/plot"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// gap is the number of spaces between the label column and the cells, and
// between two cells.
const (
	labelGap = 2
	cellGap  = 1
)

// rampSteps is the number of colors of the ramp from low to high.
const rampSteps = 16

// maxLabelShare is the divisor of the share of the width row labels may
// take.
const maxLabelShare = 3

// Row is one row of a heatmap.
type Row struct {
	// Label names the row.
	Label string

	// Values holds one value per column, 0..100. NaN marks a cell without
	// data; missing trailing values count as no data too.
	Values []float64

	// Texts optionally holds one short text per column that is set into
	// the cell at the right of its shade, such as the channel a radio
	// operates on. Empty and missing texts leave the cell to the shade.
	Texts []string
}

// Heatmap is a heatmap ready to render.
type Heatmap struct {
	theme   theme.Theme
	options options
}

// New returns a heatmap styled by a theme.
func New(heatmapTheme theme.Theme, optionFunctions ...Option) Heatmap {
	return Heatmap{theme: heatmapTheme, options: resolveOptions(optionFunctions)}
}

// Render draws the heatmap within the given width. A width of zero or less
// means unlimited.
func (heatmap Heatmap) Render(width int) string {
	if len(heatmap.options.rows) == 0 {
		return format.Clamp(heatmap.theme.Style(theme.ToneMuted).Render(heatmap.options.empty), width, heatmap.theme.Glyphs.Ellipsis)
	}

	labelWidth := heatmap.labelWidth(width)
	cellWidth := heatmap.cellWidth()
	ramp := heatmap.ramp()
	lines := make([]string, 0, len(heatmap.options.rows)+2)

	if len(heatmap.options.columns) > 0 {
		lines = append(lines, heatmap.heading(labelWidth, cellWidth))
	}

	for _, row := range heatmap.options.rows {
		lines = append(lines, heatmap.row(row, labelWidth, cellWidth, ramp))
	}

	if heatmap.options.legend {
		lines = append(lines, "", heatmap.legend(labelWidth, ramp))
	}

	return format.Clamp(strings.Join(lines, "\n"), width, heatmap.theme.Glyphs.Ellipsis)
}

// columnCount returns the number of columns: the labels, or the longest
// row when it holds more values.
func (heatmap Heatmap) columnCount() int {
	count := len(heatmap.options.columns)
	for _, row := range heatmap.options.rows {
		count = max(count, len(row.Values))
	}

	return count
}

// labelWidth returns the width of the row label column.
func (heatmap Heatmap) labelWidth(width int) int {
	labelWidth := 0
	for _, row := range heatmap.options.rows {
		labelWidth = max(labelWidth, ansi.StringWidth(row.Label))
	}

	if width > 0 {
		labelWidth = min(labelWidth, max(1, width/maxLabelShare))
	}

	return labelWidth
}

// cellWidth returns the width of a cell: wide enough for every column
// label.
func (heatmap Heatmap) cellWidth() int {
	cellWidth := heatmap.options.cellWidth
	for _, column := range heatmap.options.columns {
		cellWidth = max(cellWidth, ansi.StringWidth(column))
	}

	return cellWidth
}

// ramp returns the colors from low to high: success over warning to
// danger.
func (heatmap Heatmap) ramp() []color.Color {
	colors := heatmap.theme.Colors

	return lipgloss.Blend1D(rampSteps, colors.Success, colors.Warning, colors.Danger)
}

// heading renders the column labels, right-aligned over their cells.
func (heatmap Heatmap) heading(labelWidth, cellWidth int) string {
	cells := make([]string, 0, heatmap.columnCount())

	for index := range heatmap.columnCount() {
		label := ""
		if index < len(heatmap.options.columns) {
			label = heatmap.options.columns[index]
		}

		cells = append(cells, format.PadLeft(label, cellWidth))
	}

	return strings.Repeat(" ", labelWidth+labelGap) + heatmap.theme.Heading().Render(strings.Join(cells, strings.Repeat(" ", cellGap)))
}

// row renders one row: its label and its cells.
func (heatmap Heatmap) row(row Row, labelWidth, cellWidth int, ramp []color.Color) string {
	cells := make([]string, 0, heatmap.columnCount())

	for index := range heatmap.columnCount() {
		value := math.NaN()
		if index < len(row.Values) {
			value = row.Values[index]
		}

		text := ""
		if index < len(row.Texts) {
			text = row.Texts[index]
		}

		cells = append(cells, heatmap.labeledCell(value, text, cellWidth, ramp))
	}

	label := heatmap.theme.Style(theme.ToneText).Render(format.Fit(row.Label, labelWidth, heatmap.theme.Glyphs.Ellipsis))

	return label + strings.Repeat(" ", labelGap) + strings.Join(cells, strings.Repeat(" ", cellGap))
}

// cell renders one cell: blank without data, an empty mark for zero, and a
// shade in the ramp's color otherwise.
func (heatmap Heatmap) cell(value float64, cellWidth int, ramp []color.Color) string {
	shades := heatmap.theme.Glyphs.Shades

	switch {
	case math.IsNaN(value) || len(shades) == 0 || len(ramp) == 0:
		return strings.Repeat(" ", cellWidth)
	case value <= 0:
		return heatmap.theme.Style(theme.ToneSubtle).Render(format.Center(heatmap.theme.Glyphs.Bullet, cellWidth))
	}

	ratio := plot.Ratio(value, 0, 100)
	shade := shades[min(len(shades)-1, int(ratio*float64(len(shades))))]

	return lipgloss.NewStyle().Foreground(ramp[plot.Level(ratio, len(ramp))]).Render(strings.Repeat(shade, cellWidth))
}

// labeledCell renders a cell with a text set at its right edge: the shade
// takes the cells the text leaves. Without a text, or when the text leaves
// the shade no room, it renders the plain cell.
func (heatmap Heatmap) labeledCell(value float64, text string, cellWidth int, ramp []color.Color) string {
	shadeWidth := cellWidth - ansi.StringWidth(text) - 1
	if text == "" || shadeWidth < 1 {
		return heatmap.cell(value, cellWidth, ramp)
	}

	return heatmap.cell(value, shadeWidth, ramp) + " " + heatmap.theme.Style(theme.ToneMuted).Render(text)
}

// legend renders the line explaining the shades, aligned with the cells.
func (heatmap Heatmap) legend(labelWidth int, ramp []color.Color) string {
	shades := heatmap.theme.Glyphs.Shades
	muted := heatmap.theme.Style(theme.ToneMuted)

	var scale strings.Builder

	for index, shade := range shades {
		ratio := (float64(index) + 0.5) / float64(len(shades))
		scale.WriteString(lipgloss.NewStyle().Foreground(ramp[plot.Level(ratio, len(ramp))]).Render(strings.Repeat(shade, defaultCellWidth)))
	}

	return strings.Repeat(" ", labelWidth+labelGap) + muted.Render("0%") + " " + scale.String() + " " + muted.Render("100%")
}
