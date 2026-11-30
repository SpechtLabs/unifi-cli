// Package gauge renders a horizontal bar gauge: a label, a bar filled to a
// percentage and the value, toned by thresholds from success over warning
// to danger. A compact meter variant omits the label.
//
//	gauge.go    the Gauge and its rendering
//	options.go  the functional options
package gauge

import (
	"math"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/plot"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// gap is the number of spaces between the label and the bar.
const gap = 2

// defaultBarWidth is the bar's width when the gauge has no width limit.
const defaultBarWidth = 20

// minBarWidth is the narrowest bar worth drawing; below it the gauge shows
// only its label and value.
const minBarWidth = 3

// valueWidth is the width reserved for the percentage, "100%".
const valueWidth = 4

// Gauge is a gauge ready to render.
type Gauge struct {
	theme   theme.Theme
	options options
}

// New returns a gauge styled by a theme.
func New(gaugeTheme theme.Theme, optionFunctions ...Option) Gauge {
	return Gauge{theme: gaugeTheme, options: resolveOptions(optionFunctions)}
}

// Tone returns the tone the gauge renders in: the fixed tone, or the one
// its thresholds select for its value.
func (gauge Gauge) Tone() theme.Tone {
	if gauge.options.tone != "" {
		return gauge.options.tone
	}

	percent := gauge.options.percent
	if gauge.options.lowIsBad {
		switch {
		case percent <= gauge.options.dangerAt:
			return theme.ToneDanger
		case percent <= gauge.options.warningAt:
			return theme.ToneWarning
		}

		return theme.ToneSuccess
	}

	switch {
	case percent >= gauge.options.dangerAt:
		return theme.ToneDanger
	case percent >= gauge.options.warningAt:
		return theme.ToneWarning
	}

	return theme.ToneSuccess
}

// Render draws the gauge exactly width cells wide. A width of zero or less
// draws a bar of the default width.
func (gauge Gauge) Render(width int) string {
	label := gauge.label()
	value := gauge.value()
	labelWidth, textWidth := ansi.StringWidth(label), ansi.StringWidth(value)

	barWidth := defaultBarWidth
	if width > 0 {
		barWidth = width - labelWidth - textWidth - 1
	}

	tone := gauge.theme.Style(gauge.Tone())
	rendered := gauge.theme.Style(theme.ToneMuted).Render(label)

	if barWidth >= minBarWidth {
		filled := plot.Cells(plot.Ratio(gauge.options.percent, 0, 100), barWidth)
		if filled == 0 && gauge.options.percent > 0 {
			filled = 1
		}

		rendered += tone.Render(strings.Repeat(gauge.theme.Glyphs.BarFull, filled)) +
			gauge.theme.Style(theme.ToneSubtle).Render(strings.Repeat(gauge.theme.Glyphs.BarEmpty, barWidth-filled)) + " "
	}

	rendered += tone.Render(value)

	if width <= 0 {
		return rendered
	}

	return format.Fit(rendered, width, gauge.theme.Glyphs.Ellipsis)
}

// label returns the label column with its trailing gap, or nothing for the
// compact variant and unlabeled gauges.
func (gauge Gauge) label() string {
	if gauge.options.compact || (gauge.options.label == "" && gauge.options.labelWidth <= 0) {
		return ""
	}

	labelWidth := gauge.options.labelWidth
	if labelWidth <= 0 {
		labelWidth = ansi.StringWidth(gauge.options.label)
	}

	return format.Fit(gauge.options.label, labelWidth, gauge.theme.Glyphs.Ellipsis) + strings.Repeat(" ", gap)
}

// value returns the text after the bar: the caller's text, or the
// percentage right-aligned so stacked gauges line up.
func (gauge Gauge) value() string {
	if gauge.options.text != "" {
		return gauge.options.text
	}

	percent := gauge.options.percent
	if math.IsNaN(percent) {
		return format.PadLeft(format.Placeholder, valueWidth)
	}

	return format.PadLeft(format.Percent(math.Round(percent)), valueWidth)
}
