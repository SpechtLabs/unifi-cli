package diagram

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// The directions a line cell connects to. A cell's mask is the union of
// the directions of every line drawn through it, which is what selects
// its glyph: a corner, a junction or a straight segment.
const (
	linkUp uint8 = 1 << iota
	linkDown
	linkLeft
	linkRight
)

// cell is one cell of the line layer of a canvas.
type cell struct {
	mask   uint8
	dashed bool
	style  int
}

// span is a piece of pre-styled text placed on a canvas row. It covers
// the line cells beneath it.
type span struct {
	x     int
	width int
	text  string
}

// canvas is a growable drawing surface with a line layer, whose glyphs
// derive from how lines meet, and a text layer on top.
type canvas struct {
	theme  theme.Theme
	cells  [][]cell
	spans  [][]span
	styles []lipgloss.Style
}

// newCanvas returns an empty canvas. Style 0 is the connector style.
func newCanvas(canvasTheme theme.Theme) *canvas {
	return &canvas{
		theme:  canvasTheme,
		styles: []lipgloss.Style{lipgloss.NewStyle().Foreground(canvasTheme.Colors.Border)},
	}
}

// style registers a style and returns its index.
func (canvas *canvas) style(style lipgloss.Style) int {
	canvas.styles = append(canvas.styles, style)

	return len(canvas.styles) - 1
}

// at returns the cell at a position, growing the canvas to hold it.
// Positions left of or above the origin yield a detached cell, so drawing
// there is ignored.
func (canvas *canvas) at(x, y int) *cell {
	if x < 0 || y < 0 {
		return &cell{}
	}

	for len(canvas.cells) <= y {
		canvas.cells = append(canvas.cells, nil)
		canvas.spans = append(canvas.spans, nil)
	}

	for len(canvas.cells[y]) <= x {
		canvas.cells[y] = append(canvas.cells[y], cell{})
	}

	return &canvas.cells[y][x]
}

// horizontal draws a line along row y from x1 to x2, both included.
func (canvas *canvas) horizontal(y, x1, x2, style int, dashed bool) {
	for x := x1; x <= x2; x++ {
		target := canvas.at(x, y)
		target.style, target.dashed = style, dashed

		if x > x1 {
			target.mask |= linkLeft
		}

		if x < x2 {
			target.mask |= linkRight
		}
	}
}

// vertical draws a line along column x from y1 to y2, both included.
func (canvas *canvas) vertical(x, y1, y2, style int, dashed bool) {
	for y := y1; y <= y2; y++ {
		target := canvas.at(x, y)
		target.style, target.dashed = style, dashed

		if y > y1 {
			target.mask |= linkUp
		}

		if y < y2 {
			target.mask |= linkDown
		}
	}
}

// box draws a rectangle with its top-left corner at x, y.
func (canvas *canvas) box(x, y, width, height, style int) {
	canvas.horizontal(y, x, x+width-1, style, false)
	canvas.horizontal(y+height-1, x, x+width-1, style, false)
	canvas.vertical(x, y, y+height-1, style, false)
	canvas.vertical(x+width-1, y, y+height-1, style, false)
}

// text places pre-styled text at a position.
func (canvas *canvas) text(x, y int, text string) {
	if x < 0 || y < 0 {
		return
	}

	canvas.at(x, y)
	canvas.spans[y] = append(canvas.spans[y], span{x: x, width: ansi.StringWidth(text), text: text})
}

// glyph returns the glyph of a line cell: a junction or corner from the
// theme's border where lines meet, a straight or dashed segment otherwise.
func (canvas *canvas) glyph(target cell) string {
	border := canvas.theme.Border
	glyphs := canvas.theme.Glyphs

	// The ASCII border has no junction glyphs of its own; its corner
	// serves for all of them.
	if glyphs.Set == theme.GlyphsASCII {
		border.MiddleLeft, border.MiddleRight, border.Middle = border.TopLeft, border.TopLeft, border.TopLeft
		border.MiddleTop, border.MiddleBottom = border.TopLeft, border.TopLeft
	}

	switch target.mask {
	case linkLeft | linkRight, linkLeft, linkRight:
		if target.dashed {
			return glyphs.DashHorizontal
		}

		return border.Top
	case linkUp | linkDown, linkUp, linkDown:
		if target.dashed {
			return glyphs.DashVertical
		}

		return border.Left
	case linkDown | linkRight:
		return border.TopLeft
	case linkDown | linkLeft:
		return border.TopRight
	case linkUp | linkRight:
		return border.BottomLeft
	case linkUp | linkLeft:
		return border.BottomRight
	case linkLeft | linkRight | linkDown:
		return border.MiddleTop
	case linkLeft | linkRight | linkUp:
		return border.MiddleBottom
	case linkUp | linkDown | linkRight:
		return border.MiddleLeft
	case linkUp | linkDown | linkLeft:
		return border.MiddleRight
	}

	return border.Middle
}

// String renders the canvas: rows joined by line breaks, without trailing
// blanks.
func (canvas *canvas) String() string {
	lines := make([]string, 0, len(canvas.cells))

	for y := range canvas.cells {
		lines = append(lines, canvas.row(y))
	}

	return strings.Join(lines, "\n")
}

// row renders one row, painting runs of line cells that share a style at
// once and letting text cover the cells beneath it.
func (canvas *canvas) row(y int) string {
	var line, run strings.Builder

	runStyle, blanks := -1, 0

	flush := func() {
		if run.Len() > 0 {
			line.WriteString(canvas.styles[runStyle].Render(run.String()))
			run.Reset()
		}
	}

	starts := map[int]span{}
	for _, placed := range canvas.spans[y] {
		starts[placed.x] = placed
	}

	for x := 0; x < max(len(canvas.cells[y]), canvas.rowTextEnd(y)); x++ {
		if placed, found := starts[x]; found {
			flush()
			line.WriteString(strings.Repeat(" ", blanks) + placed.text)

			blanks = 0
			x += max(1, placed.width) - 1

			continue
		}

		if x >= len(canvas.cells[y]) || canvas.cells[y][x].mask == 0 {
			flush()

			blanks++

			continue
		}

		target := canvas.cells[y][x]
		if target.style != runStyle || blanks > 0 {
			flush()
			line.WriteString(strings.Repeat(" ", blanks))

			runStyle, blanks = target.style, 0
		}

		run.WriteString(canvas.glyph(target))
	}

	flush()

	return line.String()
}

// rowTextEnd returns the column after the last text of a row.
func (canvas *canvas) rowTextEnd(y int) int {
	end := 0
	for _, placed := range canvas.spans[y] {
		end = max(end, placed.x+placed.width)
	}

	return end
}
