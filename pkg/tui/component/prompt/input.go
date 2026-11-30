package prompt

import (
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// maskLength is how many mask characters stand for a secret once it was
// entered, so the answer line does not reveal the secret's length.
const maskLength = 8

// maskCharacter hides the characters of a secret while it is typed.
const maskCharacter = '•'

// asciiMaskCharacter is the mask of the ASCII glyph set.
const asciiMaskCharacter = '*'

// markWidth is the width of the marker in front of the field.
const markWidth = 2

// InputOptions describes one question answered by typing.
type InputOptions struct {
	// Title is the question.
	Title string

	// Description explains where the answer comes from, one paragraph per
	// entry.
	Description []string

	// Placeholder is shown while the field is empty.
	Placeholder string

	// Initial prefills the field.
	Initial string

	// Secret masks what is typed and never echoes it.
	Secret bool

	// Validate returns what is wrong with an answer, or "" when it is fine.
	// Nil accepts every non-empty answer.
	Validate func(answer string) string
}

// Input is the interactive model of one typed answer.
type Input struct {
	theme    theme.Theme
	options  InputOptions
	value    []rune
	position int
	offset   int
	width    int
	problem  string
	done     bool
	canceled bool
}

var _ tea.Model = Input{}

// NewInput returns the model of a typed question.
func NewInput(inputTheme theme.Theme, options InputOptions) Input {
	value := []rune(options.Initial)

	return Input{theme: inputTheme, options: options, value: value, position: len(value)}
}

// mask returns the mask character of a theme's glyph set.
func mask(inputTheme theme.Theme) rune {
	if inputTheme.Glyphs.Set == theme.GlyphsASCII {
		return asciiMaskCharacter
	}

	return maskCharacter
}

// Init implements tea.Model.
func (input Input) Init() tea.Cmd {
	return nil
}

// Update handles a key press, pasted text or a resize.
func (input Input) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	var command tea.Cmd

	switch typed := message.(type) {
	case tea.WindowSizeMsg:
		input.width = typed.Width
	case tea.PasteMsg:
		input.problem = ""
		input.insert(printable(typed.Content))
	case tea.KeyPressMsg:
		command = input.press(typed)
	}

	input.scroll()

	return input, command
}

// press handles one key.
func (input *Input) press(key tea.KeyPressMsg) tea.Cmd {
	switch key.String() {
	case keyInterrupt, keyEscape:
		input.canceled = true

		return tea.Quit
	case keyEnter:
		if problem := input.check(); problem != "" {
			input.problem = problem

			return nil
		}

		input.done = true

		return tea.Quit
	case "left", "ctrl+b", "right", "ctrl+f", "home", "ctrl+a", "end", "ctrl+e":
		input.move(key.String())

		return nil
	}

	input.edit(key)
	input.problem = ""

	return nil
}

// room is how many characters of the text fit the line. One cell stays free
// for the cursor behind the last character. Zero means the text is drawn in
// full, because the width is unknown or too small to scroll in.
func (input Input) room() int {
	room := input.width - markWidth - 1
	if input.width <= 0 || room < 2 {
		return 0
	}

	return room
}

// scroll moves the drawn part of a text longer than the line just far
// enough to keep the cursor on it.
func (input *Input) scroll() {
	room := input.room()
	if room == 0 || len(input.value) <= room {
		input.offset = 0

		return
	}

	input.offset = max(min(input.offset, input.position), input.position-room)
	input.offset = min(max(input.offset, 0), len(input.value)-room)
}

// move shifts the cursor within the line. It leaves a shown problem alone:
// moving is not yet a correction.
func (input *Input) move(key string) {
	switch key {
	case "left", "ctrl+b":
		input.position = max(0, input.position-1)
	case "right", "ctrl+f":
		input.position = min(len(input.value), input.position+1)
	case "home", "ctrl+a":
		input.position = 0
	case "end", "ctrl+e":
		input.position = len(input.value)
	}
}

// edit applies a key that changes the text.
func (input *Input) edit(key tea.KeyPressMsg) {
	switch key.String() {
	case "backspace", "ctrl+h":
		if input.position > 0 {
			input.value = slices.Delete(input.value, input.position-1, input.position)
			input.position--
		}
	case "delete", "ctrl+d":
		if input.position < len(input.value) {
			input.value = slices.Delete(input.value, input.position, input.position+1)
		}
	case "ctrl+u":
		input.value = slices.Delete(input.value, 0, input.position)
		input.position = 0
	case "ctrl+k":
		input.value = input.value[:input.position]
	default:
		input.insert(printable(key.Text))
	}
}

// insert puts text at the cursor and moves the cursor behind it.
func (input *Input) insert(text []rune) {
	input.value = slices.Insert(input.value, input.position, text...)
	input.position += len(text)
}

// printable drops control characters, such as the line break at the end of
// a pasted key.
func printable(text string) []rune {
	kept := make([]rune, 0, len(text))

	for _, char := range text {
		if unicode.IsPrint(char) {
			kept = append(kept, char)
		}
	}

	return kept
}

// check validates the current answer.
func (input Input) check() string {
	answer := input.Value()
	if answer == "" {
		return "An answer is required."
	}

	if input.options.Validate == nil {
		return ""
	}

	return input.options.Validate(answer)
}

// View implements tea.Model. While the question is open the terminal's own
// cursor sits at the insertion point of the field; once it is answered the
// cursor is hidden.
func (input Input) View() tea.View {
	finished := input.done || input.canceled
	view := tea.NewView(finalFrame(input.Render(), finished))

	if !finished {
		column, row := input.CursorPosition()
		view.Cursor = tea.NewCursor(column, row)
		view.Cursor.Shape = tea.CursorBar
		view.Cursor.Color = input.theme.Color(theme.TonePrimary)
	}

	return view
}

// CursorPosition returns the column and row of the insertion point within
// the rendered question, counted from its top left corner.
func (input Input) CursorPosition() (column, row int) {
	_, before := input.window()
	row = len(questionLines(input.theme, input.options.Title, input.options.Description, input.width))

	return markWidth + format.Width(before), row
}

// Render draws the question, or its one-line summary once it was answered.
func (input Input) Render() string {
	if input.canceled {
		return canceledLine(input.theme, input.options.Title)
	}

	if input.done {
		answer := input.Value()
		if input.options.Secret {
			answer = strings.Repeat(string(mask(input.theme)), maskLength)
		}

		return answeredLine(input.theme, input.options.Title, answer)
	}

	lines := questionLines(input.theme, input.options.Title, input.options.Description, input.width)
	lines = append(lines, cursorMark(input.theme)+input.field())

	if input.problem != "" {
		lines = append(lines, indent+input.theme.Style(theme.ToneDanger).Render(input.problem))
	}

	lines = append(lines, helpLine(input.theme, "enter confirm", "esc cancel"))

	return format.Clamp(strings.Join(lines, "\n"), input.width, "")
}

// field draws what was typed so far, or the placeholder while nothing was.
// A secret is drawn as one mask character per typed character.
func (input Input) field() string {
	if len(input.value) == 0 {
		return input.theme.Style(theme.ToneSubtle).Render(input.options.Placeholder)
	}

	shown, _ := input.window()

	return input.theme.Style(theme.ToneText).Render(shown)
}

// window returns the part of the text that is drawn and, of that, the part
// in front of the cursor. Text longer than the line scrolls so that the
// cursor stays visible, with an ellipsis where text is cut off.
func (input Input) window() (shown, beforeCursor string) {
	text := slices.Clone(input.value)
	if input.options.Secret {
		for index := range text {
			text[index] = mask(input.theme)
		}
	}

	room := input.room()
	if room == 0 || len(text) <= room {
		return string(text), string(text[:input.position])
	}

	start := min(input.offset, len(text)-room)
	visible := slices.Clone(text[start : start+room])
	ellipsis := []rune(input.theme.Glyphs.Ellipsis)

	if start > 0 && len(ellipsis) == 1 {
		visible[0] = ellipsis[0]
	}

	if start+room < len(text) && len(ellipsis) == 1 {
		visible[room-1] = ellipsis[0]
	}

	return string(visible), string(visible[:min(max(input.position-start, 0), room)])
}

// Value returns the trimmed answer.
func (input Input) Value() string {
	return strings.TrimSpace(string(input.value))
}

// Canceled reports whether the question was dismissed.
func (input Input) Canceled() bool {
	return input.canceled
}
