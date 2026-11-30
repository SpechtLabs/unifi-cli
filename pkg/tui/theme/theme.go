// Package theme holds unifi-cli's design tokens.
//
// A theme file (a Definition) names a palette and maps semantic tokens onto
// it once for dark and once for light terminals. Resolving a Definition for a
// Scheme yields a Theme: concrete colors, a border set and a glyph set that
// every component in pkg/tui/component renders with. Components never pick
// colors themselves, so a theme file restyles the whole application.
//
//	theme.go       Theme, Tokens and the style helpers components share
//	definition.go  the theme file format and its resolution into a Theme
//	glyphs.go      the glyph sets (unicode, ascii)
//	catalog.go     the Catalog of built-in and user themes
//	builtin/       the theme files that ship with the binary
package theme

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// Scheme selects the dark or the light variant of a theme.
type Scheme string

const (
	// Dark is the variant for terminals with a dark background.
	Dark Scheme = "dark"

	// Light is the variant for terminals with a light background.
	Light Scheme = "light"
)

// Tokens is the resolved set of semantic colors of one scheme.
type Tokens struct {
	// Background is the terminal background the theme was designed for. It
	// is only painted where a component needs an explicit fill.
	Background color.Color

	// Surface is the fill of raised elements such as selected rows.
	Surface color.Color

	// Border is the color of panel borders and rules.
	Border color.Color

	// Text is the primary text color.
	Text color.Color

	// Muted is the color of secondary text such as labels and headers.
	Muted color.Color

	// Subtle is the color of the least important marks: grid lines, empty
	// bar segments, placeholders.
	Subtle color.Color

	// Primary is the brand color, used for titles, focus and key figures.
	Primary color.Color

	// Secondary is the second accent, used next to Primary in charts.
	Secondary color.Color

	// Success marks healthy state.
	Success color.Color

	// Warning marks degraded state.
	Warning color.Color

	// Danger marks failed state.
	Danger color.Color

	// Info marks neutral highlights.
	Info color.Color

	// Series is the ordered palette for chart series and categories.
	Series []color.Color
}

// Theme is a resolved theme: everything a component needs to render.
type Theme struct {
	// Name is the theme's name.
	Name string

	// Scheme is the variant the theme was resolved for.
	Scheme Scheme

	// Colors holds the semantic colors.
	Colors Tokens

	// Border is the border set of panels and tables.
	Border lipgloss.Border

	// Glyphs is the set of symbols used for status marks and charts.
	Glyphs Glyphs
}

// Tone is the semantic weight of a piece of text or a status mark.
type Tone string

// The tones components understand.
const (
	ToneText      Tone = "text"
	ToneMuted     Tone = "muted"
	ToneSubtle    Tone = "subtle"
	TonePrimary   Tone = "primary"
	ToneSecondary Tone = "secondary"
	ToneSuccess   Tone = "success"
	ToneWarning   Tone = "warning"
	ToneDanger    Tone = "danger"
	ToneInfo      Tone = "info"
)

// Color returns the color of a tone. Unknown tones render as text.
func (theme Theme) Color(tone Tone) color.Color {
	switch tone {
	case ToneMuted:
		return theme.Colors.Muted
	case ToneSubtle:
		return theme.Colors.Subtle
	case TonePrimary:
		return theme.Colors.Primary
	case ToneSecondary:
		return theme.Colors.Secondary
	case ToneSuccess:
		return theme.Colors.Success
	case ToneWarning:
		return theme.Colors.Warning
	case ToneDanger:
		return theme.Colors.Danger
	case ToneInfo:
		return theme.Colors.Info
	case ToneText:
		return theme.Colors.Text
	}

	return theme.Colors.Text
}

// Style returns a style that paints text in a tone.
func (theme Theme) Style(tone Tone) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(theme.Color(tone))
}

// Title returns the style of titles: bold in the primary color.
func (theme Theme) Title() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(theme.Colors.Primary).Bold(true)
}

// Heading returns the style of column and section headings.
func (theme Theme) Heading() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(theme.Colors.Muted).Bold(true)
}

// Strong returns the style of emphasized text.
func (theme Theme) Strong() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(theme.Colors.Text).Bold(true)
}

// SeriesColor returns the color of the n-th chart series, cycling through the
// series palette.
func (theme Theme) SeriesColor(n int) color.Color {
	if len(theme.Colors.Series) == 0 {
		return theme.Colors.Primary
	}

	if n < 0 {
		n = -n
	}

	return theme.Colors.Series[n%len(theme.Colors.Series)]
}

// seriesOf converts hex strings into a series palette.
func seriesOf(values ...string) []color.Color {
	series := make([]color.Color, 0, len(values))
	for _, value := range values {
		series = append(series, lipgloss.Color(value))
	}

	return series
}
