package gauge

import (
	"math"
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/plot"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Cells returns how many of width cells a percentage fills. It is the one
// place that decides it, for the gauge and for every meter drawn as text:
// the value is rounded to the nearest cell, but a value above zero always
// fills at least one, because an empty bar next to "9.6%" reads as "nothing"
// when it is not. Zero, negative and non-finite values fill none.
func Cells(percent float64, width int) int {
	if width <= 0 || math.IsNaN(percent) || math.IsInf(percent, 0) || percent <= 0 {
		return 0
	}

	return max(1, plot.Cells(plot.Ratio(percent, 0, 100), width))
}

// Bar returns a percentage as an unstyled bar of exactly cells glyphs,
// filled according to Cells. Use it where a meter has to be plain text, such
// as in a table cell; everywhere else render a Gauge.
func Bar(glyphs theme.Glyphs, percent float64, cells int) string {
	if cells <= 0 {
		return ""
	}

	filled := Cells(percent, cells)

	return strings.Repeat(glyphs.BarFull, filled) + strings.Repeat(glyphs.BarEmpty, cells-filled)
}
