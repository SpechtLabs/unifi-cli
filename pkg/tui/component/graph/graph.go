// Package graph renders an area chart over several rows, in the manner of
// btop: braille dots give two columns and four rows of resolution per cell
// when the glyph set allows them, level glyphs are the fallback. A second
// series can be mirrored below the baseline, each plot fades toward the
// baseline in its series color, and y-axis labels are optional.
//
//	graph.go    the Graph, its layout and its rendering
//	plot.go     turning column heights into rows of braille or level glyphs
//	options.go  the functional options
package graph

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/plot"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// minPlotWidth is the narrowest plot the axis may leave; below it the axis
// is dropped.
const minPlotWidth = 4

// Graph is a graph ready to render.
type Graph struct {
	theme   theme.Theme
	options options
}

// New returns a graph styled by a theme.
func New(graphTheme theme.Theme, optionFunctions ...Option) Graph {
	return Graph{theme: graphTheme, options: resolveOptions(optionFunctions)}
}

// area describes one of the two plots of a graph.
type area struct {
	values  []float64
	highest float64
	rows    int
	down    bool
	color   color.Color
}

// Render draws the graph exactly width cells wide and height lines tall.
// The newest values sit at the right edge; a series longer than the plot
// is averaged down to it. A width or height of zero or less yields the
// empty string.
func (graph Graph) Render(width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}

	up, down := graph.areas(height)
	labels := graph.labels(up, down, height)
	axisWidth := format.BlockWidth(strings.Join(labels, "\n")) + 1

	if !graph.options.axis || width-axisWidth < minPlotWidth {
		labels, axisWidth = nil, 0
	}

	plotWidth := width - axisWidth
	rows := append(graph.plot(up, plotWidth), graph.plot(down, plotWidth)...)
	muted := graph.theme.Style(theme.ToneMuted)

	for index := range rows {
		if labels != nil {
			rows[index] = muted.Render(format.PadLeft(labels[index], axisWidth-1)) + " " + rows[index]
		}
	}

	return strings.Join(rows, "\n")
}

// areas splits the height between the upward plot and, when a mirrored
// series is set and there is room for it, the downward plot.
func (graph Graph) areas(height int) (up, down area) {
	up = area{
		values: graph.options.values, rows: height,
		highest: ceiling(graph.options.values, graph.options.maximum),
		color:   graph.theme.SeriesColor(graph.options.series),
	}

	if graph.options.mirror == nil || height < 2 {
		return up, area{}
	}

	up.rows = (height + 1) / 2
	down = area{
		values: graph.options.mirror, rows: height / 2, down: true,
		highest: ceiling(graph.options.mirror, graph.options.mirrorMax),
		color:   graph.theme.SeriesColor(graph.options.mirrorSeries),
	}

	return up, down
}

// ceiling returns the value of a full plot: the fixed maximum, or the
// series' largest value, and never less than a hair above zero so an idle
// series stays flat.
func ceiling(values []float64, fixed *float64) float64 {
	_, highest := plot.Bounds(values)
	if fixed != nil {
		highest = *fixed
	}

	if highest <= 0 {
		return 1
	}

	return highest
}

// labels returns one y-axis label per line: the upward maximum on the
// first line, and zero, or the mirrored maximum, on the last.
func (graph Graph) labels(up, down area, height int) []string {
	labels := make([]string, height)
	labels[height-1] = graph.options.formatter(0)

	if down.rows > 0 {
		labels[up.rows-1] = graph.options.formatter(0)
		labels[height-1] = graph.options.formatter(down.highest)
	}

	labels[0] = graph.options.formatter(up.highest)

	return labels
}

// plot renders one area as its rows, top line first, each painted in its
// step of the gradient.
func (graph Graph) plot(plotted area, width int) []string {
	if plotted.rows <= 0 {
		return nil
	}

	braille := graph.theme.Glyphs.Braille
	levels := graph.theme.Glyphs.Spark
	perCell, perRow := 1, len(levels)

	if braille {
		perCell, perRow = brailleColumns, brailleRows
	}

	heights := columnHeights(plotted, width*perCell, plotted.rows*perRow)
	colors := graph.gradient(plotted)
	lines := make([]string, plotted.rows)

	for row := range plotted.rows {
		var cells string
		if braille {
			cells = brailleRow(heights, row, plotted.down)
		} else {
			cells = levelRow(heights, row, plotted.down, levels, graph.theme.Glyphs.BarFull)
		}

		// Row 0 touches the baseline: it is the last line of an upward
		// plot and the first line of a downward one.
		line := plotted.rows - 1 - row
		if plotted.down {
			line = row
		}

		lines[line] = lipgloss.NewStyle().Foreground(colors[row]).Render(format.PadRight(cells, width))
	}

	return lines
}

// gradient returns one color per row from the baseline outward: a fade
// from the subtle color to the series color, or the flat series color.
func (graph Graph) gradient(plotted area) []color.Color {
	if graph.options.flat || plotted.rows == 1 {
		colors := make([]color.Color, plotted.rows)
		for index := range colors {
			colors[index] = plotted.color
		}

		return colors
	}

	// One extra step, skipped, keeps the baseline row from being painted in
	// the pure subtle color, which would read as an axis, not as data.
	blended := lipgloss.Blend1D(plotted.rows+1, graph.theme.Colors.Subtle, plotted.color)
	if len(blended) < plotted.rows+1 {
		return graph.gradient(area{rows: 1, color: plotted.color})
	}

	return blended[1:]
}

// Width returns the width of the plot of a graph rendered at width, less
// the y-axis labels, so callers can size the series they pass.
func (graph Graph) Width(width, height int) int {
	if !graph.options.axis || height <= 0 {
		return max(0, width)
	}

	up, down := graph.areas(height)
	axisWidth := 1

	for _, label := range graph.labels(up, down, height) {
		axisWidth = max(axisWidth, ansi.StringWidth(label)+1)
	}

	if width-axisWidth < minPlotWidth {
		return max(0, width)
	}

	return width - axisWidth
}
