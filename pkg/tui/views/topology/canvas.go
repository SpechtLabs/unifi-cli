package topology

import (
	"strings"

	"charm.land/bubbles/v2/viewport"
	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// horizontalStep is the number of cells left and right scroll.
const horizontalStep = 8

// Canvas is the scrollable surface an interactive topology is shown on: it
// holds a drawing that may be larger than the screen, scrolls it in both
// directions without ever leaving it, centers it on its root, and names the
// directions in which more of it lies. `unifi topology --watch` and the
// Topology tab of the dashboard both show their drawing on one.
//
// A Canvas is a value: its methods return the changed canvas.
type Canvas struct {
	viewport viewport.Model
}

// NewCanvas returns an empty canvas.
func NewCanvas() Canvas {
	canvas := Canvas{viewport: viewport.New()}
	canvas.viewport.SetHorizontalStep(horizontalStep)

	return canvas
}

// Sized returns the canvas at the given size. The scroll position is kept
// as far as the drawing allows.
func (canvas Canvas) Sized(width, height int) Canvas {
	canvas.viewport.SetWidth(max(1, width))
	canvas.viewport.SetHeight(max(1, height))

	return canvas
}

// Holding returns the canvas with a new drawing. The scroll position is
// kept as far as the new drawing allows, so a refresh does not move it.
func (canvas Canvas) Holding(drawing string) Canvas {
	canvas.viewport.SetContent(drawing)

	return canvas
}

// Top returns the canvas scrolled to the first line.
func (canvas Canvas) Top() Canvas {
	canvas.viewport.GotoTop()

	return canvas
}

// Centered returns the canvas scrolled horizontally so that the root of
// the drawing, which is what its first line holds, sits in the middle. A
// drawing that fits the width is not scrolled.
func (canvas Canvas) Centered() Canvas {
	drawing := canvas.viewport.GetContent()
	width := canvas.viewport.Width()

	if layout.Width(drawing) <= width {
		canvas.viewport.SetXOffset(0)

		return canvas
	}

	first, _, _ := strings.Cut(ansi.Strip(drawing), "\n")
	trimmed := strings.TrimLeft(first, " ")
	root := format.Width(first) - format.Width(trimmed) + format.Width(strings.TrimRight(trimmed, " "))/2

	canvas.viewport.SetXOffset(max(0, min(root-width/2, layout.Width(drawing)-width)))

	return canvas
}

// Scrolled returns the canvas after a scrolling key: the arrows and h, j,
// k, page up and down and space, home and end, g and G. The second result
// reports whether the key was one of them.
func (canvas Canvas) Scrolled(pressed string) (Canvas, bool) {
	switch pressed {
	case "up", "k":
		canvas.viewport.ScrollUp(1)
	case "down", "j":
		canvas.viewport.ScrollDown(1)
	case "left", "h":
		canvas.viewport.ScrollLeft(horizontalStep)
	case "right":
		canvas.viewport.ScrollRight(horizontalStep)
	case "pgup":
		canvas.viewport.PageUp()
	case "pgdown", "space":
		canvas.viewport.PageDown()
	case "home", "g":
		canvas.viewport.GotoTop()
	case "end", "G":
		canvas.viewport.GotoBottom()
	default:
		return canvas, false
	}

	return canvas, true
}

// Offset returns the column and the line the canvas is scrolled to.
func (canvas Canvas) Offset() (column, line int) {
	return canvas.viewport.XOffset(), canvas.viewport.YOffset()
}

// Height returns the number of lines the canvas shows.
func (canvas Canvas) Height() int {
	return canvas.viewport.Height()
}

// Hint names the directions in which the drawing continues beyond the
// canvas, as in "more: ← → ↓", or "" when all of it is visible.
func (canvas Canvas) Hint(glyphs theme.Glyphs) string {
	left, right := "←", "→"
	if glyphs.Set == theme.GlyphsASCII {
		left, right = "<", ">"
	}

	directions := []string{}
	column, _ := canvas.Offset()

	if column > 0 {
		directions = append(directions, left)
	}

	if column+canvas.viewport.Width() < layout.Width(canvas.viewport.GetContent()) {
		directions = append(directions, right)
	}

	if !canvas.viewport.AtTop() {
		directions = append(directions, glyphs.ArrowUp)
	}

	if !canvas.viewport.AtBottom() {
		directions = append(directions, glyphs.ArrowDown)
	}

	if len(directions) == 0 {
		return ""
	}

	return "more: " + strings.Join(directions, " ")
}

// View draws the visible part of the drawing, exactly as large as the
// canvas.
func (canvas Canvas) View() string {
	return layout.Box(canvas.viewport.View(), canvas.viewport.Width(), canvas.viewport.Height())
}

// Drawing renders a site for a canvas of the given width: fitted to the
// width where the layout adapts to it or the drawing fits anyway, at its
// natural width otherwise, for the canvas to scroll.
func Drawing(topologyTheme theme.Theme, site Site, width int, options Options) string {
	natural := Render(topologyTheme, site, 0, options)
	if options.Layout == LayoutAuto || options.Layout == "" || layout.Width(natural) <= width {
		return Render(topologyTheme, site, width, options)
	}

	return natural
}

// scrollKeys names the keys that scroll the canvas, in the glyph set.
func scrollKeys(glyphs theme.Glyphs) string {
	if glyphs.Set == theme.GlyphsASCII {
		return "arrows"
	}

	return glyphs.ArrowUp + "/" + glyphs.ArrowDown + "/←/→"
}
