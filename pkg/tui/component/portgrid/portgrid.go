// Package portgrid renders a switch faceplate: the ports as a grid laid
// out like the front of a real switch, odd ports on top and even ports
// below, SFP cages set apart at the right, every port drawn in the glyph and
// the color of its link speed and marked when it delivers PoE or is the
// uplink.
//
//	portgrid.go  the Grid, its layout and its rendering
//	legend.go    port states, their marks and the legend line
//	options.go   the functional options
package portgrid

import (
	"slices"
	"strconv"
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// The spacing of the faceplate, in cells.
const (
	cellGap  = 1
	groupGap = 2
	sfpGap   = 4
)

// singleRowPorts is the largest number of copper ports laid out in one
// row, as on desktop switches.
const singleRowPorts = 8

// groupColumns is the number of columns per block on switches wide enough
// to be divided into blocks.
const groupColumns = 6

// Port is one port of a switch.
type Port struct {
	// Idx is the port number printed on the faceplate.
	Idx int

	// Up reports whether the port has link.
	Up bool

	// Enabled reports whether the port is administratively enabled.
	Enabled bool

	// SpeedMbps is the negotiated link speed in Mbps.
	SpeedMbps int

	// PoE reports whether the port delivers power.
	PoE bool

	// Uplink reports whether the port is the switch's uplink.
	Uplink bool

	// SFP reports whether the port is an SFP cage, which is set apart
	// from the copper ports.
	SFP bool
}

// Grid is a faceplate ready to render.
type Grid struct {
	theme   theme.Theme
	options options
}

// New returns a faceplate styled by a theme.
func New(gridTheme theme.Theme, optionFunctions ...Option) Grid {
	return Grid{theme: gridTheme, options: resolveOptions(optionFunctions)}
}

// column is one column of the faceplate: a port on top and, on two-row
// faceplates, one below, preceded by lead blank cells.
type column struct {
	top    *Port
	bottom *Port
	lead   int
}

// Render draws the faceplate within the given width, wrapping the columns
// into several banks when they do not fit. A width of zero or less means
// unlimited.
func (grid Grid) Render(width int) string {
	if len(grid.options.ports) == 0 {
		return format.Clamp(grid.theme.Style(theme.ToneMuted).Render(grid.options.empty), width, grid.theme.Glyphs.Ellipsis)
	}

	ports := slices.Clone(grid.options.ports)
	slices.SortStableFunc(ports, func(left, right Port) int { return left.Idx - right.Idx })

	columns, twoRows := layout(ports)
	cellWidth := len(strconv.Itoa(ports[len(ports)-1].Idx)) + 1
	blocks := []string{}

	for _, bank := range banks(columns, cellWidth, width) {
		blocks = append(blocks, grid.bank(bank, cellWidth, twoRows))
	}

	if !grid.options.hideLegend {
		blocks = append(blocks, grid.legend(ports, width))
	}

	return format.Clamp(strings.Join(blocks, "\n\n"), width, "")
}

// layout arranges sorted ports into columns: the copper ports first, then
// the SFP cages. It reports whether the faceplate has two rows.
func layout(ports []Port) ([]column, bool) {
	copper, cages := []*Port{}, []*Port{}

	for index := range ports {
		if ports[index].SFP {
			cages = append(cages, &ports[index])

			continue
		}

		copper = append(copper, &ports[index])
	}

	twoRows := len(copper) > singleRowPorts
	columns := pair(copper, twoRows)

	if len(columns) > singleRowPorts {
		for index := groupColumns; index < len(columns); index += groupColumns {
			columns[index].lead = groupGap
		}
	}

	cageColumns := pair(cages, twoRows)
	if len(columns) > 0 && len(cageColumns) > 0 {
		cageColumns[0].lead = sfpGap
	}

	return append(columns, cageColumns...), twoRows
}

// pair groups ports into columns of one or two.
func pair(ports []*Port, twoRows bool) []column {
	columns := []column{}

	for index := 0; index < len(ports); index++ {
		next := column{top: ports[index]}

		if twoRows && index+1 < len(ports) {
			index++
			next.bottom = ports[index]
		}

		columns = append(columns, next)
	}

	return columns
}

// banks wraps columns into rows of columns that fit the width, breaking
// between blocks where it can. A column's lead is dropped at the start of
// a bank.
func banks(columns []column, cellWidth, width int) [][]column {
	wrapped := [][]column{}
	current := make([]column, 0, len(columns))
	used := 0

	for index, next := range columns {
		needed := next.lead + cellGap + cellWidth
		block := needed

		if next.lead > 0 {
			block = next.lead + blockWidth(columns[index:], cellWidth)
		}

		if width > 0 && len(current) > 0 && (used+needed > width || (used+block > width && block-next.lead <= width)) {
			wrapped = append(wrapped, current)
			current, used = nil, 0
		}

		if len(current) == 0 {
			next.lead = 0
			needed = cellWidth
		}

		current = append(current, next)
		used += needed
	}

	return append(wrapped, current)
}

// blockWidth returns the width of the block that starts with the first of
// columns and ends before the next column with a lead.
func blockWidth(columns []column, cellWidth int) int {
	width := 0

	for index, next := range columns {
		if index > 0 && next.lead > 0 {
			break
		}

		width += cellGap + cellWidth
	}

	return width
}

// bank renders one bank: the numbers of the top ports, the top ports, and
// on two-row faceplates the bottom ports and their numbers.
func (grid Grid) bank(columns []column, cellWidth int, twoRows bool) string {
	var topNumbers, topPorts, bottomPorts, bottomNumbers strings.Builder

	for index, next := range columns {
		lead := next.lead
		if index > 0 {
			lead += cellGap
		}

		spacer := strings.Repeat(" ", lead)

		topNumbers.WriteString(spacer + grid.number(next.top, cellWidth))
		topPorts.WriteString(spacer + grid.port(next.top, cellWidth))
		bottomPorts.WriteString(spacer + grid.port(next.bottom, cellWidth))
		bottomNumbers.WriteString(spacer + grid.number(next.bottom, cellWidth))
	}

	lines := []string{topNumbers.String(), topPorts.String()}
	if twoRows {
		lines = append(lines, bottomPorts.String(), bottomNumbers.String())
	}

	return strings.Join(lines, "\n")
}

// number renders a port's number, right-aligned over the port's glyph.
func (grid Grid) number(port *Port, cellWidth int) string {
	if port == nil {
		return strings.Repeat(" ", cellWidth)
	}

	return grid.theme.Style(theme.ToneMuted).Render(format.PadLeft(strconv.Itoa(port.Idx), cellWidth-1)) + " "
}

// port renders a port's glyph in the tone of its state, followed by its
// mark.
func (grid Grid) port(port *Port, cellWidth int) string {
	if port == nil {
		return strings.Repeat(" ", cellWidth)
	}

	current := stateOf(*port)
	glyph := grid.theme.Style(current.tone()).Render(current.glyph(grid.theme.Glyphs))

	return strings.Repeat(" ", cellWidth-2) + glyph + grid.mark(*port)
}

// mark renders the cell after a port's glyph: the uplink arrow, the PoE
// lightning, or a blank.
func (grid Grid) mark(port Port) string {
	switch {
	case port.Uplink:
		return grid.theme.Style(theme.TonePrimary).Render(grid.theme.Glyphs.ArrowUp)
	case port.PoE && port.Up && port.Enabled:
		return grid.theme.Style(theme.ToneWarning).Render(grid.theme.Glyphs.Lightning)
	}

	return " "
}
