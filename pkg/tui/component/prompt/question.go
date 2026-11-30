// Package prompt holds the interactive questions commands ask: a typed
// answer that can be masked, a choice from a list, and a yes-or-no question.
// Each is a small bubbletea model with a pure Render, so `unifi login`, the
// context picker of `unifi ctx use` and confirmations all look alike.
//
//	question.go  the look shared by every question
//	input.go     a typed answer, optionally masked
//	select.go    a choice from a list
//	confirm.go   a yes-or-no question
package prompt

import (
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// The keys every question understands.
const (
	keyEnter     = "enter"
	keyEscape    = "esc"
	keyInterrupt = "ctrl+c"
)

// indent aligns everything below a question with its title.
const indent = "  "

// questionMark opens an unanswered question.
const questionMark = "?"

// questionLines renders the title of an open question and its description,
// wrapped to the width.
func questionLines(questionTheme theme.Theme, title string, description []string, width int) []string {
	lines := []string{
		questionTheme.Style(theme.TonePrimary).Bold(true).Render(questionMark) + " " + questionTheme.Strong().Render(title),
	}

	muted := questionTheme.Style(theme.ToneMuted)

	for _, paragraph := range description {
		wrapped := []string{paragraph}
		if width > len(indent) {
			wrapped = format.Wrap(paragraph, width-len(indent))
		}

		for _, line := range wrapped {
			lines = append(lines, indent+muted.Render(line))
		}
	}

	return lines
}

// cursorMark is the marker in front of the active line.
func cursorMark(questionTheme theme.Theme) string {
	return questionTheme.Style(theme.TonePrimary).Render(questionTheme.Glyphs.ArrowRight) + " "
}

// helpLine lists the keys of a question.
func helpLine(questionTheme theme.Theme, keys ...string) string {
	separator := " " + questionTheme.Glyphs.Separator + " "

	return indent + questionTheme.Style(theme.ToneSubtle).Render(strings.Join(keys, separator))
}

// answeredLine is what remains of a question once it was answered.
func answeredLine(questionTheme theme.Theme, title, answer string) string {
	return questionTheme.Style(theme.ToneSuccess).Render(questionTheme.Glyphs.Check) + " " +
		questionTheme.Style(theme.ToneMuted).Render(title) + "  " +
		questionTheme.Style(theme.ToneText).Render(answer)
}

// canceledLine is what remains of a question that was dismissed.
func canceledLine(questionTheme theme.Theme, title string) string {
	return questionTheme.Style(theme.ToneDanger).Render(questionTheme.Glyphs.Cross) + " " +
		questionTheme.Style(theme.ToneMuted).Render(title) + "  " +
		questionTheme.Style(theme.ToneSubtle).Render("canceled")
}

// finalFrame ends the last frame of a question with a line break. The
// program leaves the cursor on the frame's last line when it quits and
// whatever is printed next starts there, so without the break the summary of
// an answered question would be overwritten.
func finalFrame(rendered string, finished bool) string {
	if !finished {
		return rendered
	}

	return rendered + "\n"
}
