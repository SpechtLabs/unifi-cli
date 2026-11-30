// Package barchart renders ranked horizontal bars for top-N lists: a name,
// a bar proportional to the value and the value's text, as in the top
// clients by traffic.
//
//	barchart.go  the Chart and its rendering
//	options.go   the functional options
package barchart

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/plot"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// gap is the number of spaces between the label, the bar and the value.
const gap = 2

// defaultBarWidth is the bar column's width when the chart has no width
// limit.
const defaultBarWidth = 24

// minBarWidth is the narrowest bar column worth drawing; below it the chart
// shows only labels and values.
const minBarWidth = 4

// maxLabelShare is the divisor of the share of the width labels may take.
const maxLabelShare = 2

// Bar is one bar of a chart.
type Bar struct {
	// Label names the bar.
	Label string

	// Value sets the bar's length relative to the chart's maximum.
	Value float64

	// Text is the value as shown after the bar, such as "1.2 GB".
	Text string

	// Tone colors the bar. The zero value uses the chart's default color.
	Tone theme.Tone
}

// Chart is a bar chart ready to render.
type Chart struct {
	theme   theme.Theme
	options options
}

// New returns a bar chart styled by a theme.
func New(chartTheme theme.Theme, optionFunctions ...Option) Chart {
	return Chart{theme: chartTheme, options: resolveOptions(optionFunctions)}
}

// columns holds the widths of the chart's three columns.
type columns struct {
	label int
	bar   int
	text  int
}

// Render draws the chart within the given width. A width of zero or less
// draws bars of the default width.
func (chart Chart) Render(width int) string {
	bars := chart.bars()
	if len(bars) == 0 {
		return format.Clamp(chart.theme.Style(theme.ToneMuted).Render(chart.options.empty), width, chart.theme.Glyphs.Ellipsis)
	}

	layout := chart.layout(bars, width)
	highest := chart.highest(bars)
	lines := make([]string, 0, len(bars))

	for index, bar := range bars {
		line := chart.theme.Style(theme.ToneText).Render(format.Fit(bar.Label, layout.label, chart.theme.Glyphs.Ellipsis))

		if layout.bar > 0 {
			filled := plot.Cells(plot.Ratio(bar.Value, 0, highest), layout.bar)
			if filled == 0 && bar.Value > 0 {
				filled = 1
			}

			line += strings.Repeat(" ", gap) + chart.style(bar, index).Render(strings.Repeat(chart.theme.Glyphs.BarFull, filled)) +
				chart.theme.Style(theme.ToneSubtle).Render(strings.Repeat(chart.theme.Glyphs.BarEmpty, layout.bar-filled))
		}

		if layout.text > 0 {
			line += strings.Repeat(" ", gap) + chart.theme.Style(theme.ToneMuted).Render(format.FitLeft(bar.Text, layout.text, chart.theme.Glyphs.Ellipsis))
		}

		lines = append(lines, line)
	}

	return format.Clamp(strings.Join(lines, "\n"), width, chart.theme.Glyphs.Ellipsis)
}

// bars returns the bars to show, cut to the limit.
func (chart Chart) bars() []Bar {
	if chart.options.limit > 0 && len(chart.options.bars) > chart.options.limit {
		return chart.options.bars[:chart.options.limit]
	}

	return chart.options.bars
}

// highest returns the value of a full bar.
func (chart Chart) highest(bars []Bar) float64 {
	if chart.options.maximum != nil {
		return *chart.options.maximum
	}

	values := make([]float64, 0, len(bars))
	for _, bar := range bars {
		values = append(values, bar.Value)
	}

	_, highest := plot.Bounds(values)

	return highest
}

// layout sizes the columns: values keep their width, labels take at most
// half of the chart, and the bar takes the rest or is dropped when the
// chart is too narrow for it.
func (chart Chart) layout(bars []Bar, width int) columns {
	layout := columns{bar: defaultBarWidth}

	for _, bar := range bars {
		layout.label = max(layout.label, ansi.StringWidth(bar.Label))
		layout.text = max(layout.text, ansi.StringWidth(bar.Text))
	}

	if width <= 0 {
		return layout
	}

	layout.text = min(layout.text, width/maxLabelShare)
	textColumn := 0

	if layout.text > 0 {
		textColumn = layout.text + gap
	}

	layout.label = min(layout.label, max(1, (width-textColumn)/maxLabelShare))
	layout.bar = width - layout.label - textColumn - gap

	if layout.bar < minBarWidth {
		layout.bar = 0
		layout.label = max(1, width-textColumn)
	}

	return layout
}

// style returns a bar's color: its own tone, its series color, or primary.
func (chart Chart) style(bar Bar, index int) lipgloss.Style {
	switch {
	case bar.Tone != "":
		return chart.theme.Style(bar.Tone)
	case chart.options.series:
		return lipgloss.NewStyle().Foreground(chart.theme.SeriesColor(index))
	}

	return chart.theme.Style(theme.TonePrimary)
}
