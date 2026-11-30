package components

import (
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// text shows static text from the configuration: a note or a heading.
type text struct{}

func (text) Type() string { return "text" }

func (text) Sources() []dashboard.Part { return nil }

func (text) Title() string { return "Notes" }
func (text) Grows() bool   { return false }
func (text) Listing() bool { return false }

func (text) Description() string {
	return "Static text from the configuration, for notes and headings"
}

func (text) Settings() []widget.Setting {
	return []widget.Setting{
		{Name: "content", Description: "the text to show; line breaks are kept and long lines wrap"},
		{Name: "tone", Description: "color of the text: text, muted, primary, secondary, success, warning, danger or info", Default: "text"},
	}
}

func (text) Height(_ dashboard.Snapshot, width int, options widget.Options) int {
	return max(1, len(textLines(width, options)))
}

func (text) Frame(_ theme.Theme, _ dashboard.Snapshot, _ int, _ widget.Options) widget.Frame {
	return widget.Frame{}
}

func (text) Render(widgetTheme theme.Theme, _ dashboard.Snapshot, width, _ int, options widget.Options) string {
	lines := textLines(width, options)
	if len(lines) == 0 {
		return hint(widgetTheme, width, "Set the widget's `content` option to the text to show.")
	}

	style := widgetTheme.Style(theme.Tone(options.String("tone", string(theme.ToneText))))

	for index, line := range lines {
		lines[index] = style.Render(line)
	}

	return strings.Join(lines, "\n")
}

// textLines wraps the "content" option to the width.
func textLines(width int, options widget.Options) []string {
	content := strings.TrimRight(options.String("content", ""), "\n")
	if content == "" {
		return nil
	}

	lines := []string{}

	for paragraph := range strings.SplitSeq(content, "\n") {
		if strings.TrimSpace(paragraph) == "" {
			lines = append(lines, "")
			continue
		}

		lines = append(lines, format.Wrap(paragraph, width)...)
	}

	return lines
}
