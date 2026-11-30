// Package panel renders the frame of every dashboard widget: a bordered box
// with its title and an optional subtitle set into the top border, an
// optional footer set into the bottom border, and a pre-rendered body.
//
//	panel.go    the Panel and its rendering
//	options.go  the functional options
package panel

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// frame is the number of cells, and of lines, the border takes.
const frame = 2

// Panel is a panel ready to render.
type Panel struct {
	theme   theme.Theme
	options options
}

// New returns a panel styled by a theme.
func New(panelTheme theme.Theme, optionFunctions ...Option) Panel {
	return Panel{theme: panelTheme, options: resolveOptions(optionFunctions)}
}

// InnerWidth returns the width left for the body of a panel rendered at
// width, so callers can render the body to fit.
func (panel Panel) InnerWidth(width int) int {
	return max(0, width-frame-2*panel.options.padding)
}

// InnerHeight returns the number of body lines of a panel rendered at
// height.
func (panel Panel) InnerHeight(height int) int {
	return max(0, height-frame-2*panel.options.verticalPadding)
}

// Render draws the panel exactly width cells wide and height lines tall.
// A width of zero or less sizes the panel to its content; a height of zero
// or less sizes it to its body. A body taller than the panel is cut.
func (panel Panel) Render(width, height int) string {
	if width <= 0 {
		width = panel.naturalWidth()
	}

	if width < frame {
		return format.Clamp(panel.options.body, width, "")
	}

	inner := width - frame
	borderStyle, titleStyle := panel.styles()
	border := panel.theme.Border

	lines := make([]string, 0, strings.Count(panel.options.body, "\n")+1+frame)
	lines = append(lines, panel.edge(border.TopLeft, border.TopRight, inner,
		titleStyle.Render(panel.fitLabel(panel.title(), inner)),
		panel.theme.Style(panel.options.subtitleTone).Render(panel.options.subtitle)))

	side := borderStyle.Render(border.Left)
	sideRight := borderStyle.Render(border.Right)

	for _, bodyLine := range panel.bodyLines(inner, height) {
		lines = append(lines, side+bodyLine+sideRight)
	}

	lines = append(lines, panel.edge(border.BottomLeft, border.BottomRight, inner, "",
		panel.theme.Style(theme.ToneMuted).Render(panel.options.footer)))

	if height > 0 && len(lines) > height {
		lines = append(lines[:max(0, height-1)], lines[len(lines)-1])
	}

	return strings.Join(lines, "\n")
}

// styles returns the border and the title style, toned when the panel is.
func (panel Panel) styles() (border, title lipgloss.Style) {
	if panel.options.focused && panel.options.tone == "" {
		return panel.theme.Style(theme.TonePrimary), panel.theme.Style(theme.TonePrimary).Bold(true)
	}

	if panel.options.tone == "" {
		return lipgloss.NewStyle().Foreground(panel.theme.Colors.Border), panel.theme.Title()
	}

	return panel.theme.Style(panel.options.tone), panel.theme.Style(panel.options.tone).Bold(true)
}

// naturalWidth returns the width that fits the body, the title and the
// subtitle without truncation.
func (panel Panel) naturalWidth() int {
	labels := 0
	for _, label := range []string{panel.title(), panel.options.subtitle} {
		if label != "" {
			labels += ansi.StringWidth(label) + 3
		}
	}

	footer := 0
	if panel.options.footer != "" {
		footer = ansi.StringWidth(panel.options.footer) + 4
	}

	body := format.BlockWidth(panel.options.body) + 2*panel.options.padding

	return max(body, labels+1, footer) + frame
}

// fitLabel truncates a border label to the room an edge of inner cells
// leaves next to the corner rules and the label's spacing.
func (panel Panel) fitLabel(label string, inner int) string {
	return format.Truncate(label, inner-4, panel.theme.Glyphs.Ellipsis)
}

// edge draws the top or the bottom border with a label at its left and one
// at its right. The right label is dropped when the edge has no room for
// it. Labels arrive styled.
func (panel Panel) edge(leftCorner, rightCorner string, inner int, leftLabel, rightLabel string) string {
	borderStyle, _ := panel.styles()
	rule := panel.theme.Border.Top

	left := ""
	if ansi.StringWidth(leftLabel) > 0 {
		left = borderStyle.Render(rule) + " " + leftLabel + " "
	}

	right := ""
	if ansi.StringWidth(rightLabel) > 0 {
		right = " " + rightLabel + " " + borderStyle.Render(rule)
	}

	if ansi.StringWidth(left)+ansi.StringWidth(right)+1 > inner {
		right = ""
	}

	if ansi.StringWidth(left) > inner {
		left = ""
	}

	fill := inner - ansi.StringWidth(left) - ansi.StringWidth(right)

	return borderStyle.Render(leftCorner) + left + borderStyle.Render(strings.Repeat(rule, fill)) + right + borderStyle.Render(rightCorner)
}

// bodyLines returns the body fitted to the panel: every line exactly inner
// cells wide, padded vertically, and cut or filled to a fixed height.
func (panel Panel) bodyLines(inner, height int) []string {
	padding := min(panel.options.padding, inner/2)
	contentWidth := inner - 2*padding
	blank := strings.Repeat(" ", inner)
	margin := strings.Repeat(" ", padding)

	content := []string{}
	if panel.options.body != "" {
		content = strings.Split(panel.options.body, "\n")
	}

	if height > 0 {
		rows := panel.InnerHeight(height)
		content = content[:min(len(content), rows)]

		for len(content) < rows {
			content = append(content, "")
		}
	}

	lines := make([]string, 0, len(content)+2*panel.options.verticalPadding)

	for range panel.options.verticalPadding {
		lines = append(lines, blank)
	}

	for _, line := range content {
		lines = append(lines, margin+format.Fit(line, contentWidth, panel.theme.Glyphs.Ellipsis)+margin)
	}

	for range panel.options.verticalPadding {
		lines = append(lines, blank)
	}

	if height > 0 {
		lines = lines[:min(len(lines), max(0, height-frame))]
	}

	return lines
}

// focusMark is the mark set before the title of the focused panel.
const focusMark = "▸"

// title returns the title as it is set into the border: led by the focus
// mark on the focused panel.
func (panel Panel) title() string {
	if !panel.options.focused || panel.options.title == "" {
		return panel.options.title
	}

	mark := focusMark
	if panel.theme.Glyphs.Set == theme.GlyphsASCII {
		mark = ">"
	}

	return mark + " " + panel.options.title
}
