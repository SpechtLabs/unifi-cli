package prompt

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// ConfirmOptions describes one yes-or-no question.
type ConfirmOptions struct {
	// Title is the question.
	Title string

	// Description explains the consequences, one paragraph per entry.
	Description []string

	// Default is the answer enter gives.
	Default bool
}

// Confirm is the interactive model of a yes-or-no question.
type Confirm struct {
	theme    theme.Theme
	options  ConfirmOptions
	answer   bool
	width    int
	done     bool
	canceled bool
}

var _ tea.Model = Confirm{}

// NewConfirm returns the model of a yes-or-no question.
func NewConfirm(confirmTheme theme.Theme, options ConfirmOptions) Confirm {
	return Confirm{theme: confirmTheme, options: options, answer: options.Default}
}

// Init implements tea.Model.
func (confirm Confirm) Init() tea.Cmd {
	return nil
}

// Update handles a key press or a resize.
func (confirm Confirm) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch typed := message.(type) {
	case tea.WindowSizeMsg:
		confirm.width = typed.Width
	case tea.KeyPressMsg:
		switch typed.String() {
		case keyInterrupt, keyEscape:
			confirm.canceled = true

			return confirm, tea.Quit
		case "y", "Y":
			confirm.answer, confirm.done = true, true

			return confirm, tea.Quit
		case "n", "N":
			confirm.answer, confirm.done = false, true

			return confirm, tea.Quit
		case keyEnter:
			confirm.done = true

			return confirm, tea.Quit
		}
	}

	return confirm, nil
}

// View implements tea.Model.
func (confirm Confirm) View() tea.View {
	return tea.NewView(finalFrame(confirm.Render(), confirm.done || confirm.canceled))
}

// Render draws the question, or its one-line summary once it was answered.
func (confirm Confirm) Render() string {
	if confirm.canceled {
		return canceledLine(confirm.theme, confirm.options.Title)
	}

	if confirm.done {
		return answeredLine(confirm.theme, confirm.options.Title, format.Bool(confirm.answer))
	}

	keys := "[y/N]"
	if confirm.options.Default {
		keys = "[Y/n]"
	}

	lines := questionLines(confirm.theme, confirm.options.Title+" "+keys, confirm.options.Description, confirm.width)

	return format.Clamp(strings.Join(lines, "\n"), confirm.width, "")
}

// Answer returns the given answer.
func (confirm Confirm) Answer() bool {
	return confirm.answer
}

// Canceled reports whether the question was dismissed.
func (confirm Confirm) Canceled() bool {
	return confirm.canceled
}
