package diagram

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/status"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// The geometry of a node's box, in cells.
const (
	boxFrame   = 2
	boxPadding = 1
	iconGap    = 2
)

// markWidth returns the width a node's status mark and the space after it
// take on the title line: nothing for a node without a tone.
func (diagram Diagram) markWidth(node Node) int {
	if node.Tone == "" {
		return 0
	}

	return ansi.StringWidth(status.Glyph(diagram.theme.Glyphs, node.Tone)) + 1
}

// boxSize returns the natural size of a node's box, border included: wide
// enough for its title line and subtitles, capped at the maximum width.
func (diagram Diagram) boxSize(node Node) (width, height int) {
	mark := diagram.markWidth(node)
	content := mark + ansi.StringWidth(node.Title)

	if node.Icon != "" {
		content += iconGap + ansi.StringWidth(node.Icon)
	}

	for _, line := range node.Subtitle {
		content = max(content, mark+ansi.StringWidth(line))
	}

	width = content + boxFrame + 2*boxPadding

	return max(minBoxWidth, min(width, diagram.options.maxBoxWidth)), 1 + len(node.Subtitle) + boxFrame
}

// drawBox draws a node's box of the given width with its top-left corner
// at x, y: the border, the title line with the status mark and the kind
// icon, and the subtitle lines.
func (diagram Diagram) drawBox(surface *canvas, node Node, x, y, width int) {
	if surface == nil {
		return
	}

	_, height := diagram.boxSize(node)

	borderStyle := 0
	if node.Tone == theme.ToneDanger || node.Tone == theme.ToneWarning {
		borderStyle = surface.style(diagram.theme.Style(node.Tone))
	}

	surface.box(x, y, width, height, borderStyle)

	content := width - boxFrame - 2*boxPadding
	if content <= 0 {
		return
	}

	surface.text(x+1+boxPadding, y+1, diagram.titleLine(node, content))

	mark := min(diagram.markWidth(node), content)
	muted := diagram.theme.Style(theme.ToneMuted)

	for index, line := range node.Subtitle {
		text := strings.Repeat(" ", mark) + muted.Render(format.Fit(line, content-mark, diagram.theme.Glyphs.Ellipsis))
		surface.text(x+1+boxPadding, y+2+index, text)
	}
}

// titleLine renders a node's title line exactly content cells wide: the
// status mark, the title, and the kind icon at the right edge. The icon is
// dropped when it would leave the title no room.
func (diagram Diagram) titleLine(node Node, content int) string {
	glyphs := diagram.theme.Glyphs

	mark := ""
	if node.Tone != "" && content > 2 {
		mark = status.Mark(diagram.theme, node.Tone) + " "
	}

	icon := ""
	if node.Icon != "" && content-ansi.StringWidth(mark)-ansi.StringWidth(node.Icon)-iconGap >= minTitleWidth {
		icon = diagram.theme.Style(theme.ToneMuted).Render(node.Icon)
	}

	room := content - ansi.StringWidth(mark) - ansi.StringWidth(icon)
	if icon != "" {
		room -= iconGap
	}

	title := diagram.theme.Strong().Render(format.Fit(node.Title, room, glyphs.Ellipsis))
	if icon != "" {
		title += strings.Repeat(" ", iconGap) + icon
	}

	return mark + title
}

// minTitleWidth is the least room a title keeps before the kind icon is
// dropped in its favor.
const minTitleWidth = 4

// edgeLabel returns the text set onto the line between a node and its
// parent: the edge's label, led by the wireless mark for wireless links.
func (diagram Diagram) edgeLabel(node Node) string {
	if !node.Edge.Wireless {
		return node.Edge.Label
	}

	if node.Edge.Label == "" {
		return diagram.theme.Glyphs.Wireless
	}

	return diagram.theme.Glyphs.Wireless + " " + node.Edge.Label
}

// edgeDetail returns the styled second line of a node's edge, or "".
func (diagram Diagram) edgeDetail(node Node) string {
	if node.Edge.Detail == "" {
		return ""
	}

	tone := node.Edge.DetailTone
	if tone == "" {
		tone = theme.ToneMuted
	}

	return diagram.theme.Style(tone).Render(node.Edge.Detail)
}
