package portgrid

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// legendGap is the number of spaces between two legend entries.
const legendGap = 2

// The link speeds, in Mbps, from which a port counts into a tier.
const (
	speedTenGigabit   = 10000
	speedMultiGigabit = 2500
	speedGigabit      = 1000
)

// state is what a port's glyph and color tell.
type state string

const (
	// The speed tiers are named the way format.Speed names link speeds,
	// so that the legend and a port table next to it use the same words.
	stateTenGigabit   state = "10 GbE"
	stateMultiGigabit state = "2.5 GbE"
	stateGigabit      state = "1 GbE"
	stateFast         state = "100 FE"
	stateDown         state = "down"
	stateDisabled     state = "disabled"
)

// states lists the states in legend order.
func states() []state {
	return []state{stateTenGigabit, stateMultiGigabit, stateGigabit, stateFast, stateDown, stateDisabled}
}

// stateOf returns the state of a port. A port that is up without a known
// speed counts as gigabit.
func stateOf(port Port) state {
	switch {
	case !port.Enabled:
		return stateDisabled
	case !port.Up:
		return stateDown
	case port.SpeedMbps >= speedTenGigabit:
		return stateTenGigabit
	case port.SpeedMbps >= speedMultiGigabit:
		return stateMultiGigabit
	case port.SpeedMbps >= speedGigabit || port.SpeedMbps <= 0:
		return stateGigabit
	}

	return stateFast
}

// tone returns the tone a state is colored in: one per speed tier, subtle
// for ports without link.
func (current state) tone() theme.Tone {
	switch current {
	case stateTenGigabit:
		return theme.ToneSecondary
	case stateMultiGigabit:
		return theme.TonePrimary
	case stateGigabit:
		return theme.ToneSuccess
	case stateFast:
		return theme.ToneWarning
	case stateDown, stateDisabled:
		return theme.ToneSubtle
	}

	return theme.ToneSubtle
}

// glyph returns the glyph a state is drawn with. Every speed tier has its
// own glyph, so that the tiers can be told apart without color: on a
// monochrome terminal, in a log file, or by someone who cannot tell the
// colors apart. The faster the link, the fuller the glyph.
//
// The ASCII set is chosen to be read without the legend: a ramp from a full
// "#" down to a "-" for links, a "." for a port without link, an "x" for a
// disabled one.
func (current state) glyph(glyphs theme.Glyphs) string {
	ascii := glyphs.Set == theme.GlyphsASCII

	switch current {
	case stateDown:
		return pick(ascii, ".", glyphs.PortDown)
	case stateDisabled:
		return pick(ascii, "x", glyphs.PortDisabled)
	case stateTenGigabit:
		return pick(ascii, "#", "█")
	case stateMultiGigabit:
		return pick(ascii, "=", "▆")
	case stateGigabit:
		return pick(ascii, "+", "▄")
	case stateFast:
		return pick(ascii, "-", "▂")
	}

	return glyphs.PortUp
}

// poeMark returns the mark of a port that delivers power: the theme's
// lightning, or in ASCII a "p", which says "power" on its own.
func poeMark(glyphs theme.Glyphs) string {
	return pick(glyphs.Set == theme.GlyphsASCII, "p", glyphs.Lightning)
}

// pick returns the ASCII or the Unicode form of a glyph.
func pick(ascii bool, asciiGlyph, unicodeGlyph string) string {
	if ascii {
		return asciiGlyph
	}

	return unicodeGlyph
}

// legend renders the line explaining the states and marks that occur
// among the ports, wrapped to the width.
func (grid Grid) legend(ports []Port, width int) string {
	present := map[state]bool{}
	poe, uplink := false, false

	for _, port := range ports {
		present[stateOf(port)] = true
		poe = poe || (port.PoE && port.Up && port.Enabled)
		uplink = uplink || port.Uplink
	}

	muted := grid.theme.Style(theme.ToneMuted)
	entries := []string{}

	for _, current := range states() {
		if present[current] {
			entries = append(entries, grid.theme.Style(current.tone()).Render(current.glyph(grid.theme.Glyphs))+" "+muted.Render(string(current)))
		}
	}

	if poe {
		entries = append(entries, grid.theme.Style(theme.ToneWarning).Render(poeMark(grid.theme.Glyphs))+" "+muted.Render("PoE"))
	}

	if uplink {
		entries = append(entries, grid.theme.Style(theme.TonePrimary).Render(grid.theme.Glyphs.ArrowUp)+" "+muted.Render("uplink"))
	}

	return flow(entries, width)
}

// flow joins entries with the legend gap, starting a new line whenever the
// next entry would exceed the width.
func flow(entries []string, width int) string {
	var legend strings.Builder

	used := 0

	for _, entry := range entries {
		entryWidth := ansi.StringWidth(entry)

		switch {
		case used == 0:
		case width > 0 && used+legendGap+entryWidth > width:
			legend.WriteString("\n")

			used = 0
		default:
			legend.WriteString(strings.Repeat(" ", legendGap))

			used += legendGap
		}

		legend.WriteString(entry)

		used += entryWidth
	}

	return legend.String()
}
