// Package status renders state: a mark and a text in the tone of the state,
// as in "● Online", and compact badges such as a PoE pill. The mark's shape
// follows the tone, so state stays readable without color.
//
//	status.go   the Status, its rendering and the tone-to-mark helpers
//	options.go  the functional options
package status

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Status is a status ready to render.
type Status struct {
	theme   theme.Theme
	options options
}

// New returns a status styled by a theme.
func New(statusTheme theme.Theme, optionFunctions ...Option) Status {
	return Status{theme: statusTheme, options: resolveOptions(optionFunctions)}
}

// Glyph returns the mark of a tone: a dot for healthy and neutral states, a
// warning sign for degraded ones, a cross for failed ones and an empty dot
// for inactive (muted, subtle) ones.
func Glyph(glyphs theme.Glyphs, tone theme.Tone) string {
	switch tone { //nolint:exhaustive // every other tone uses the dot
	case theme.ToneWarning:
		return glyphs.Warning
	case theme.ToneDanger:
		return glyphs.Cross
	case theme.ToneMuted, theme.ToneSubtle:
		return glyphs.DotEmpty
	}

	return glyphs.Dot
}

// Mark returns the colored mark of a tone on its own.
func Mark(statusTheme theme.Theme, tone theme.Tone) string {
	return statusTheme.Style(tone).Render(Glyph(statusTheme.Glyphs, tone))
}

// Text returns a mark followed by text, both in the tone, as in "● Online".
func Text(statusTheme theme.Theme, text string, tone theme.Tone) string {
	return New(statusTheme, WithText(text), WithTone(tone)).Render(0)
}

// Badge returns text as a compact pill in the tone.
func Badge(statusTheme theme.Theme, text string, tone theme.Tone) string {
	return New(statusTheme, WithText(text), WithTone(tone), WithBadge(true)).Render(0)
}

// Render draws the status within the given width, truncating the text. A
// width of zero or less means unlimited.
func (status Status) Render(width int) string {
	if status.options.badge {
		return status.badge(width)
	}

	glyph := status.options.glyph
	if glyph == "" {
		glyph = Glyph(status.theme.Glyphs, status.options.tone)
	}

	style := status.theme.Style(status.options.tone)
	if status.options.text == "" {
		return status.cut(style.Render(glyph), width)
	}

	if width > 0 && width < ansi.StringWidth(glyph)+2 {
		return status.cut(style.Render(glyph), width)
	}

	text := status.cut(status.options.text, width-ansi.StringWidth(glyph)-1)

	return style.Render(glyph + " " + text)
}

// badge draws the pill: the text on the surface fill, or in brackets with
// the ASCII glyph set, where a fill cannot be relied on.
func (status Status) badge(width int) string {
	const edges = 2

	if width > 0 && width <= edges {
		return ""
	}

	text := status.cut(status.options.text, width-edges)
	style := status.theme.Style(status.options.tone).Bold(true)

	if status.theme.Glyphs.Set == theme.GlyphsASCII {
		return style.Render("[" + text + "]")
	}

	return style.Background(status.theme.Colors.Surface).Render(" " + text + " ")
}

// cut truncates text to width; a width of zero or less means unlimited.
func (status Status) cut(text string, width int) string {
	if width <= 0 {
		return text
	}

	return format.Truncate(text, width, status.theme.Glyphs.Ellipsis)
}
