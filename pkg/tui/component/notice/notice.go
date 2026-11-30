// Package notice renders the messages commands end with: a marked headline
// for success, information, warnings and errors, optional detail and hint
// lines, and the layout of humane errors with their advice and causes.
//
//	notice.go   the Notice, its kinds and its rendering
//	options.go  the functional options
package notice

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// indent is the number of cells blocks under the headline are indented by.
const indent = 2

// Kind is the kind of a notice.
type Kind string

const (
	// KindSuccess reports that something worked.
	KindSuccess Kind = "success"

	// KindInfo reports something neutral.
	KindInfo Kind = "info"

	// KindWarning reports something the user should look at.
	KindWarning Kind = "warning"

	// KindError reports a failure.
	KindError Kind = "error"
)

// Notice is a notice ready to render.
type Notice struct {
	theme   theme.Theme
	options options
}

// New returns a notice styled by a theme.
func New(noticeTheme theme.Theme, optionFunctions ...Option) Notice {
	return Notice{theme: noticeTheme, options: resolveOptions(optionFunctions)}
}

// Success returns a success notice with optional hints.
func Success(noticeTheme theme.Theme, message string, hints ...string) Notice {
	return New(noticeTheme, WithKind(KindSuccess), WithMessage(message), WithHints(hints...))
}

// Info returns an informational notice with optional hints.
func Info(noticeTheme theme.Theme, message string, hints ...string) Notice {
	return New(noticeTheme, WithKind(KindInfo), WithMessage(message), WithHints(hints...))
}

// Warning returns a warning notice with optional hints.
func Warning(noticeTheme theme.Theme, message string, hints ...string) Notice {
	return New(noticeTheme, WithKind(KindWarning), WithMessage(message), WithHints(hints...))
}

// Error returns the notice of a humane error: its message, its advice and
// its cause chain, outermost cause first.
func Error(noticeTheme theme.Theme, message string, advice []string, causes []string) Notice {
	return New(noticeTheme, WithKind(KindError), WithMessage(message), WithAdvice(advice...), WithCauses(causes...))
}

// Render lays the notice out for the given width, wrapping long lines with
// a hanging indent. A width of zero or less means unlimited.
func (notice Notice) Render(width int) string {
	glyph, tone := notice.mark()
	style := notice.theme.Style(tone)

	lines := notice.block(style.Render(glyph)+" ", 0, notice.options.message, style.Bold(true), width)

	for _, detail := range notice.options.details {
		lines = append(lines, notice.block("", indent, detail, notice.theme.Style(theme.ToneText), width)...)
	}

	lines = notice.list(lines, "Advice:", notice.theme.Glyphs.Bullet, notice.options.advice, notice.theme.Style(theme.ToneText), width)
	lines = notice.list(lines, "Caused by:", notice.theme.Glyphs.ArrowRight, notice.options.causes, notice.theme.Style(theme.ToneMuted), width)

	if len(notice.options.hints) > 0 && (len(notice.options.advice) > 0 || len(notice.options.causes) > 0) {
		lines = append(lines, "")
	}

	arrow := notice.theme.Style(theme.ToneSubtle).Render(notice.theme.Glyphs.ArrowRight) + " "
	for _, hint := range notice.options.hints {
		lines = append(lines, notice.block(arrow, indent, hint, notice.theme.Style(theme.ToneMuted), width)...)
	}

	return strings.Join(lines, "\n")
}

// mark returns the glyph and the tone of the notice's kind.
func (notice Notice) mark() (string, theme.Tone) {
	glyphs := notice.theme.Glyphs

	switch notice.options.kind {
	case KindSuccess:
		return glyphs.Check, theme.ToneSuccess
	case KindWarning:
		return glyphs.Warning, theme.ToneWarning
	case KindError:
		return glyphs.Cross, theme.ToneDanger
	case KindInfo:
		return glyphs.Dot, theme.ToneInfo
	}

	return glyphs.Dot, theme.ToneInfo
}

// list appends a headed, bulleted block, preceded by a blank line. Without
// items it appends nothing.
func (notice Notice) list(lines []string, heading, bullet string, items []string, style lipgloss.Style, width int) []string {
	if len(items) == 0 {
		return lines
	}

	lines = append(lines, "", format.Clamp(strings.Repeat(" ", indent)+notice.theme.Heading().Render(heading), width, ""))
	marker := notice.theme.Style(theme.ToneSubtle).Render(bullet) + " "

	for _, item := range items {
		lines = append(lines, notice.block(marker, 2*indent, item, style, width)...)
	}

	return lines
}

// block renders text behind a marker, indented by margin cells. Lines the
// text wraps onto hang under its first character.
func (notice Notice) block(marker string, margin int, text string, style lipgloss.Style, width int) []string {
	lead := margin + ansi.StringWidth(marker)
	room := 0

	if width > 0 {
		room = max(1, width-lead)
	}

	wrapped := format.WrapWords(text, room)
	lines := make([]string, 0, len(wrapped))

	for index, line := range wrapped {
		prefix := strings.Repeat(" ", lead)
		if index == 0 {
			prefix = strings.Repeat(" ", margin) + marker
		}

		lines = append(lines, prefix+style.Render(line))
	}

	return lines
}
