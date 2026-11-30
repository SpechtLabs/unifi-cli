// Package footer renders the key-hint bar at the bottom of interactive
// screens, as in "q quit  tab next  ? help", with the keys in the primary
// tone and an optional right-aligned status text.
//
//	footer.go   the Footer and its rendering
//	options.go  the functional options
package footer

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// gap is the number of spaces between two hints.
const gap = 2

// Binding is one key hint.
type Binding struct {
	// Key is the key or chord, such as "q" or "ctrl+r".
	Key string

	// Label says what the key does, such as "quit".
	Label string
}

// Footer is a key-hint bar ready to render.
type Footer struct {
	theme   theme.Theme
	options options
}

// New returns a key-hint bar styled by a theme.
func New(footerTheme theme.Theme, optionFunctions ...Option) Footer {
	return Footer{theme: footerTheme, options: resolveOptions(optionFunctions)}
}

// Render draws the bar within the given width, dropping the hints that do
// not fit. A width of zero or less means unlimited.
func (footer Footer) Render(width int) string {
	status := footer.options.status
	if width > 0 && ansi.StringWidth(status) > width/2 {
		status = ""
	}

	room := width
	if status != "" {
		room = width - ansi.StringWidth(status) - gap
	}

	hints, hintsWidth := footer.hints(room, width > 0)
	if status == "" {
		return hints
	}

	spacer := gap
	if width > 0 {
		spacer = width - hintsWidth - ansi.StringWidth(status)
	}

	return hints + strings.Repeat(" ", spacer) + footer.theme.Style(theme.ToneMuted).Render(status)
}

// hints renders as many bindings as fit into room, returning the rendering
// and its width. The first binding is truncated instead of dropped.
func (footer Footer) hints(room int, limited bool) (string, int) {
	key := footer.theme.Style(theme.TonePrimary).Bold(true)
	label := footer.theme.Style(theme.ToneMuted)

	var line strings.Builder

	used := 0

	for _, binding := range footer.options.bindings {
		lead := 0
		if used > 0 {
			lead = gap
		}

		hintWidth := ansi.StringWidth(binding.Key) + 1 + ansi.StringWidth(binding.Label)
		if limited && used+lead+hintWidth > room {
			if used == 0 {
				cut := format.Truncate(key.Render(binding.Key)+" "+label.Render(binding.Label), room, footer.theme.Glyphs.Ellipsis)

				return cut, ansi.StringWidth(cut)
			}

			break
		}

		line.WriteString(strings.Repeat(" ", lead) + key.Render(binding.Key) + " " + label.Render(binding.Label))

		used += lead + hintWidth
	}

	return line.String(), used
}
