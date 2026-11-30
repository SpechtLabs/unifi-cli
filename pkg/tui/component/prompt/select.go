package prompt

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// choiceGap separates a choice's label from its detail.
const choiceGap = 3

// Choice is one entry of a selection.
type Choice struct {
	// Label names the choice.
	Label string

	// Detail is a short muted description next to the label.
	Detail string
}

// SelectOptions describes one question answered by picking from a list.
type SelectOptions struct {
	// Title is the question.
	Title string

	// Description explains the choice, one paragraph per entry.
	Description []string

	// Choices are the entries to pick from.
	Choices []Choice

	// Selected is the index of the entry the cursor starts on.
	Selected int
}

// Select is the interactive model of one choice from a list.
type Select struct {
	theme    theme.Theme
	options  SelectOptions
	cursor   int
	width    int
	done     bool
	canceled bool
}

var _ tea.Model = Select{}

// NewSelect returns the model of a selection.
func NewSelect(selectTheme theme.Theme, options SelectOptions) Select {
	cursor := options.Selected
	if cursor < 0 || cursor >= len(options.Choices) {
		cursor = 0
	}

	return Select{theme: selectTheme, options: options, cursor: cursor}
}

// Init implements tea.Model.
func (selection Select) Init() tea.Cmd {
	return nil
}

// Update handles a key press or a resize.
func (selection Select) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch typed := message.(type) {
	case tea.WindowSizeMsg:
		selection.width = typed.Width
	case tea.KeyPressMsg:
		switch typed.String() {
		case keyInterrupt, keyEscape, "q":
			selection.canceled = true

			return selection, tea.Quit
		case keyEnter:
			if len(selection.options.Choices) == 0 {
				return selection, nil
			}

			selection.done = true

			return selection, tea.Quit
		case "up", "k", "shift+tab":
			selection.move(-1)
		case "down", "j", "tab":
			selection.move(1)
		case "home", "g":
			selection.cursor = 0
		case "end", "G":
			selection.cursor = max(0, len(selection.options.Choices)-1)
		}
	}

	return selection, nil
}

// move shifts the cursor, wrapping around at both ends.
func (selection *Select) move(delta int) {
	count := len(selection.options.Choices)
	if count == 0 {
		return
	}

	selection.cursor = (selection.cursor + delta + count) % count
}

// View implements tea.Model.
func (selection Select) View() tea.View {
	return tea.NewView(finalFrame(selection.Render(), selection.done || selection.canceled))
}

// Render draws the list, or its one-line summary once a choice was made.
func (selection Select) Render() string {
	if selection.canceled {
		return canceledLine(selection.theme, selection.options.Title)
	}

	if selection.done {
		return answeredLine(selection.theme, selection.options.Title, selection.options.Choices[selection.cursor].Label)
	}

	lines := questionLines(selection.theme, selection.options.Title, selection.options.Description, selection.width)

	labelWidth := 0
	for _, choice := range selection.options.Choices {
		labelWidth = max(labelWidth, format.Width(choice.Label))
	}

	for index, choice := range selection.options.Choices {
		marker, labelStyle := indent, selection.theme.Style(theme.ToneText)
		if index == selection.cursor {
			marker, labelStyle = cursorMark(selection.theme), selection.theme.Style(theme.TonePrimary).Bold(true)
		}

		line := marker + labelStyle.Render(format.PadRight(choice.Label, labelWidth))
		if choice.Detail != "" {
			line += strings.Repeat(" ", choiceGap) + selection.theme.Style(theme.ToneMuted).Render(choice.Detail)
		}

		lines = append(lines, line)
	}

	lines = append(lines, helpLine(selection.theme,
		selection.theme.Glyphs.ArrowUp+"/"+selection.theme.Glyphs.ArrowDown+" move", "enter select", "esc cancel"))

	return format.Clamp(strings.Join(lines, "\n"), selection.width, selection.theme.Glyphs.Ellipsis)
}

// Index returns the index of the chosen entry.
func (selection Select) Index() int {
	return selection.cursor
}

// Canceled reports whether the question was dismissed.
func (selection Select) Canceled() bool {
	return selection.canceled
}
