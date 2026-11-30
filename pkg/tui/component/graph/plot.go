package graph

import (
	"math"
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/plot"
)

// A braille cell holds two columns of four dots.
const (
	brailleColumns = 2
	brailleRows    = 4
	brailleBlank   = 0x2800
)

// brailleBits returns the dot bits of the columns of a braille cell,
// listed from the bottom dot to the top dot.
func brailleBits() [brailleColumns][brailleRows]rune {
	return [brailleColumns][brailleRows]rune{
		{0x40, 0x04, 0x02, 0x01},
		{0x80, 0x20, 0x10, 0x08},
	}
}

// columnHeights scales an area's values to count columns of units height:
// the newest value sits in the last column, missing older columns stay
// empty, and a series longer than count is averaged down. Values above
// zero keep at least one unit, so activity never disappears.
func columnHeights(plotted area, count, units int) []int {
	heights := make([]int, max(0, count))
	values := plotted.values

	if len(values) > count {
		values = plot.Resample(values, count)
	}

	offset := count - len(values)

	for index, value := range values {
		height := int(math.Round(plot.Ratio(value, 0, plotted.highest) * float64(units)))
		if height == 0 && value > 0 {
			height = 1
		}

		heights[offset+index] = height
	}

	return heights
}

// filled returns how many of perRow units a column of the given height
// fills in a row, counting rows from the baseline.
func filled(height, row, perRow int) int {
	return max(0, min(perRow, height-row*perRow))
}

// brailleRow renders one row of an area as braille cells. Heights holds
// two columns per cell. A downward area fills its dots from the top.
func brailleRow(heights []int, row int, down bool) string {
	bits := brailleBits()

	var cells strings.Builder

	for cell := 0; cell+1 < len(heights); cell += brailleColumns {
		pattern := brailleColumn(bits[0], filled(heights[cell], row, brailleRows), down) |
			brailleColumn(bits[1], filled(heights[cell+1], row, brailleRows), down)

		if pattern == 0 {
			cells.WriteByte(' ')

			continue
		}

		cells.WriteRune(brailleBlank + pattern)
	}

	return cells.String()
}

// brailleColumn returns the bits of one column of a braille cell with
// count dots set, from the bottom for an upward area and from the top for
// a downward one.
func brailleColumn(bits [brailleRows]rune, count int, down bool) rune {
	pattern := rune(0)

	for dot := range count {
		if down {
			dot = brailleRows - 1 - dot
		}

		pattern |= bits[dot]
	}

	return pattern
}

// levelRow renders one row of an area with level glyphs, one column per
// cell. Level glyphs only grow upward, so a downward area draws a cell
// full once it is at least half filled.
func levelRow(heights []int, row int, down bool, levels []string, full string) string {
	var cells strings.Builder

	for _, height := range heights {
		fill := filled(height, row, len(levels))

		switch {
		case fill == 0, down && fill*2 < len(levels):
			cells.WriteByte(' ')
		case down:
			cells.WriteString(full)
		default:
			cells.WriteString(levels[fill-1])
		}
	}

	return cells.String()
}
