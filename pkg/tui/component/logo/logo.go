// Package logo renders the banner of `unifi version` and the shell
// welcome: the name "unifi" in plain letters drawn from line segments, in a
// gradient from the primary to the secondary color, with an optional
// tagline and version. It draws letters only, no logo artwork.
//
//	logo.go     the Logo and its rendering
//	options.go  the functional options
package logo

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// name is the name the logo spells.
const name = "unifi"

// gap is the number of spaces between the letters and the text beside
// them.
const gap = 3

// letters returns the rows of the name drawn from heavy line segments. The
// letters are text, so they are not part of a theme's glyph set; with the
// ASCII glyph set the logo falls back to the plain name.
func letters() []string {
	return []string{
		"╻ ╻ ┏┓╻ ╻ ┏━╸ ╻",
		"┃ ┃ ┃┗┫ ┃ ┣╸  ┃",
		"┗━┛ ╹ ╹ ╹ ╹   ╹",
	}
}

// Logo is a logo ready to render.
type Logo struct {
	theme   theme.Theme
	options options
}

// New returns a logo styled by a theme.
func New(logoTheme theme.Theme, optionFunctions ...Option) Logo {
	return Logo{theme: logoTheme, options: resolveOptions(optionFunctions)}
}

// Render draws the logo within the given width: the drawn letters with the
// text beside them, the text below them when the width is short, or the
// compact single line when even the letters do not fit or the glyph set is
// ASCII. A width of zero or less means unlimited.
func (logo Logo) Render(width int) string {
	rows := letters()
	lettersWidth := format.BlockWidth(strings.Join(rows, "\n"))

	if logo.options.compact || logo.theme.Glyphs.Set == theme.GlyphsASCII || (width > 0 && width < lettersWidth) {
		return logo.compact(width)
	}

	text := logo.text()
	textWidth := format.BlockWidth(strings.Join(text, "\n"))
	beside := width <= 0 || lettersWidth+gap+textWidth <= width

	lines := make([]string, 0, len(rows)+len(text))

	for index, row := range rows {
		line := logo.gradient(row)

		// The text sits beside the lower rows, so it reads as a caption.
		textIndex := index - (len(rows) - len(text))
		if beside && textIndex >= 0 && textIndex < len(text) {
			line += strings.Repeat(" ", gap) + text[textIndex]
		}

		lines = append(lines, line)
	}

	if !beside {
		lines = append(lines, text...)
	}

	return format.Clamp(strings.Join(lines, "\n"), width, logo.theme.Glyphs.Ellipsis)
}

// text returns the styled tagline and version lines that are set.
func (logo Logo) text() []string {
	text := []string{}
	if logo.options.tagline != "" {
		text = append(text, logo.theme.Strong().Render(logo.options.tagline))
	}

	if logo.options.version != "" {
		text = append(text, logo.theme.Style(theme.ToneMuted).Render(logo.options.version))
	}

	return text
}

// compact renders the single-line variant.
func (logo Logo) compact(width int) string {
	parts := []string{logo.theme.Title().Render(name)}
	if logo.options.tagline != "" {
		parts = append(parts, logo.theme.Style(theme.ToneText).Render(logo.options.tagline))
	}

	if logo.options.version != "" {
		parts = append(parts, logo.theme.Style(theme.ToneMuted).Render(logo.options.version))
	}

	return format.Clamp(strings.Join(parts, "  "), width, logo.theme.Glyphs.Ellipsis)
}

// gradient paints a row of the letters column by column, blending from the
// primary to the secondary color.
func (logo Logo) gradient(row string) string {
	rowWidth := ansi.StringWidth(row)
	colors := lipgloss.Blend1D(rowWidth, logo.theme.Colors.Primary, logo.theme.Colors.Secondary)

	var painted strings.Builder

	column := 0

	for _, char := range row {
		if char == ' ' || column >= len(colors) {
			painted.WriteRune(char)
		} else {
			painted.WriteString(lipgloss.NewStyle().Foreground(colors[column]).Bold(true).Render(string(char)))
		}

		column++
	}

	return painted.String()
}
