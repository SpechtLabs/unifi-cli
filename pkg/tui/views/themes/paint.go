package themes

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// paintMarker is the text the background sequence is rendered around to
// learn where it starts.
const paintMarker = "x"

// paint puts a block on a background color: every line is padded to width
// cells and the background is re-applied after each style reset inside the
// line, so components that only set foreground colors keep the background
// between their segments. This is what lets the preview show the light
// scheme truthfully on a dark terminal and the other way around.
func paint(block string, width int, background color.Color) string {
	opening, _, found := strings.Cut(lipgloss.NewStyle().Background(background).Render(paintMarker), paintMarker)
	if !found || opening == "" {
		return block
	}

	lines := strings.Split(block, "\n")
	for index, line := range lines {
		padded := format.PadRight(line, width)
		lines[index] = opening + strings.ReplaceAll(padded, ansi.ResetStyle, ansi.ResetStyle+opening) + ansi.ResetStyle
	}

	return strings.Join(lines, "\n")
}

// pad surrounds a block with a margin of blank cells: horizontal cells left
// and right, vertical lines above and below.
func pad(block string, width, horizontal, vertical int) string {
	inner := max(0, width-2*horizontal)
	margin := strings.Repeat(" ", horizontal)
	lines := make([]string, 0, strings.Count(block, "\n")+1+2*vertical)

	for range vertical {
		lines = append(lines, "")
	}

	for line := range strings.SplitSeq(format.Clamp(block, inner, ""), "\n") {
		lines = append(lines, margin+format.PadRight(line, inner)+margin)
	}

	for range vertical {
		lines = append(lines, "")
	}

	return strings.Join(lines, "\n")
}
