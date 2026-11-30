// Package sparkline renders a series as a single row of level glyphs,
// resampled to the width it is given.
//
//	sparkline.go  the Sparkline and its rendering
//	options.go    the functional options
package sparkline

import (
	"math"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/plot"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Sparkline is a sparkline ready to render.
type Sparkline struct {
	theme   theme.Theme
	options options
}

// New returns a sparkline styled by a theme.
func New(sparklineTheme theme.Theme, optionFunctions ...Option) Sparkline {
	return Sparkline{theme: sparklineTheme, options: resolveOptions(optionFunctions)}
}

// Render draws the sparkline exactly width cells wide, resampling the
// values. A width of zero or less draws one cell per value. Without values
// it draws an empty baseline.
func (sparkline Sparkline) Render(width int) string {
	levels := sparkline.theme.Glyphs.Spark
	if len(levels) == 0 {
		return ""
	}

	if width <= 0 {
		width = len(sparkline.options.values)
	}

	if len(sparkline.options.values) == 0 {
		return sparkline.theme.Style(theme.ToneSubtle).Render(strings.Repeat(levels[0], max(0, width)))
	}

	lowest, highest := sparkline.bounds()

	var cells strings.Builder

	for _, value := range plot.Resample(sparkline.options.values, width) {
		cells.WriteString(levels[plot.Level(plot.Ratio(value, lowest, highest), len(levels))])
	}

	return sparkline.style().Render(cells.String())
}

// bounds returns the values drawn at the lowest and the highest level.
func (sparkline Sparkline) bounds() (lowest, highest float64) {
	lowest, highest = plot.Bounds(sparkline.options.values)
	lowest = math.Min(0, lowest)

	if sparkline.options.minimum != nil {
		lowest = *sparkline.options.minimum
	}

	if sparkline.options.maximum != nil {
		highest = *sparkline.options.maximum
	}

	return lowest, highest
}

// style returns the sparkline's color: its series color or its tone.
func (sparkline Sparkline) style() lipgloss.Style {
	if sparkline.options.series != nil {
		return lipgloss.NewStyle().Foreground(sparkline.theme.SeriesColor(*sparkline.options.series))
	}

	return sparkline.theme.Style(sparkline.options.tone)
}
