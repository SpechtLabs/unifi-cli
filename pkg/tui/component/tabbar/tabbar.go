// Package tabbar renders a tab bar: the labels in a row with the active one
// emphasized, over a rule whose bold segment marks the active tab.
//
//	tabbar.go   the Bar and its rendering
//	options.go  the functional options
package tabbar

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// padding is the number of spaces on each side of a tab's label.
const padding = 2

// Bar is a tab bar ready to render.
type Bar struct {
	theme   theme.Theme
	options options
}

// New returns a tab bar styled by a theme.
func New(barTheme theme.Theme, optionFunctions ...Option) Bar {
	return Bar{theme: barTheme, options: resolveOptions(optionFunctions)}
}

// Render draws the bar within the given width. When the tabs do not fit,
// the bar scrolls so the active tab stays visible. A width of zero or less
// means unlimited; the rule then ends with the last tab.
func (bar Bar) Render(width int) string {
	if len(bar.options.labels) == 0 {
		return ""
	}

	first, last := bar.window(width)

	var labels, rule strings.Builder

	used := 0

	for index := first; index <= last; index++ {
		label := bar.label(index, width)
		cellWidth := ansi.StringWidth(label) + 2*padding
		style, ruleStyle, ruleGlyph := bar.styles(index == bar.options.active)

		labels.WriteString(strings.Repeat(" ", padding) + style.Render(label) + strings.Repeat(" ", padding))
		rule.WriteString(ruleStyle.Render(strings.Repeat(ruleGlyph, cellWidth)))

		used += cellWidth
	}

	if bar.options.hideRule {
		return format.Clamp(labels.String(), width, "")
	}

	_, ruleStyle, ruleGlyph := bar.styles(false)
	rule.WriteString(ruleStyle.Render(strings.Repeat(ruleGlyph, max(0, width-used))))

	return format.Clamp(labels.String()+"\n"+rule.String(), width, "")
}

// label returns a tab's label, truncated to a bar that is narrower than
// the label alone.
func (bar Bar) label(index, width int) string {
	if width <= 0 {
		return bar.options.labels[index]
	}

	return format.Truncate(bar.options.labels[index], max(1, width-2*padding), bar.theme.Glyphs.Ellipsis)
}

// styles returns the label style, the rule style and the rule glyph of an
// active or an inactive tab.
func (bar Bar) styles(active bool) (label, rule lipgloss.Style, glyph string) {
	if active {
		return bar.theme.Title(), bar.theme.Style(theme.TonePrimary), bar.theme.Glyphs.RuleBold
	}

	return bar.theme.Style(theme.ToneMuted), lipgloss.NewStyle().Foreground(bar.theme.Colors.Border), bar.theme.Glyphs.Rule
}

// window returns the range of tabs to show: all of them when they fit,
// otherwise the active tab with as many neighbors before and then after it
// as fit.
func (bar Bar) window(width int) (first, last int) {
	count := len(bar.options.labels)
	if width <= 0 {
		return 0, count - 1
	}

	first, last = bar.options.active, bar.options.active
	used := bar.cell(first)

	for last+1 < count && first == 0 && used+bar.cell(last+1) <= width {
		last++
		used += bar.cell(last)
	}

	for first > 0 && used+bar.cell(first-1) <= width {
		first--
		used += bar.cell(first)
	}

	for last+1 < count && used+bar.cell(last+1) <= width {
		last++
		used += bar.cell(last)
	}

	return first, last
}

// cell returns the width a tab takes in the bar.
func (bar Bar) cell(index int) int {
	return ansi.StringWidth(bar.options.labels[index]) + 2*padding
}
