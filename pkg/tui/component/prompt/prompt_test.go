package prompt_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/prompt"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// width is the terminal width the goldens are rendered at.
const width = 80

// The keys the tests press.
func enter() tea.Msg     { return tea.KeyPressMsg{Code: tea.KeyEnter} }
func escape() tea.Msg    { return tea.KeyPressMsg{Code: tea.KeyEscape} }
func down() tea.Msg      { return tea.KeyPressMsg{Code: tea.KeyDown} }
func up() tea.Msg        { return tea.KeyPressMsg{Code: tea.KeyUp} }
func backspace() tea.Msg { return tea.KeyPressMsg{Code: tea.KeyBackspace} }
func interrupt() tea.Msg { return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl} }

// typed returns the key presses that type text.
func typed(text string) []tea.Msg {
	keys := make([]tea.Msg, 0, len(text))
	for _, char := range text {
		keys = append(keys, tea.KeyPressMsg{Code: char, Text: string(char)})
	}

	return keys
}

// drive feeds messages to a model and reports whether it asked to quit.
func drive(t *testing.T, model tea.Model, messages ...tea.Msg) (tea.Model, bool) {
	t.Helper()

	quit := false

	for _, message := range messages {
		var command tea.Cmd

		model, command = model.Update(message)
		if command == nil {
			continue
		}

		if _, isQuit := command().(tea.QuitMsg); isQuit {
			quit = true
		}
	}

	return model, quit
}

func TestInput(t *testing.T) {
	t.Parallel()

	options := prompt.InputOptions{
		Title:       "API key",
		Description: []string{"Paste the Site Manager API key. It is stored in your OS keychain, never in the configuration file."},
		Placeholder: "paste here",
		Secret:      true,
		Validate: func(answer string) string {
			if len(answer) < 4 {
				return "That is too short to be an API key."
			}

			return ""
		},
	}

	sized := func() tea.Model {
		model, _ := prompt.NewInput(tuitest.Theme(), options).Update(tea.WindowSizeMsg{Width: width, Height: 24})

		return model
	}

	t.Run("empty shows the placeholder", func(t *testing.T) {
		t.Parallel()

		tuitest.Golden(t, "input_empty", sized().(prompt.Input).Render())
	})

	t.Run("an empty answer is refused", func(t *testing.T) {
		t.Parallel()

		model, quit := drive(t, sized(), enter())
		if quit {
			t.Fatalf("an empty answer was accepted")
		}

		if rendered := tuitest.Strip(model.(prompt.Input).Render()); !strings.Contains(rendered, "An answer is required.") {
			t.Errorf("no problem shown:\n%s", rendered)
		}
	})

	t.Run("a secret is masked while typed and never rendered", func(t *testing.T) {
		t.Parallel()

		model, _ := drive(t, sized(), typed("s3cr")...)
		model, _ = drive(t, model, typed("et!")...)
		model, _ = drive(t, model, backspace())

		input := model.(prompt.Input)
		if input.Value() != "s3cret" {
			t.Errorf("value = %q, want s3cret", input.Value())
		}

		rendered := input.Render()
		if strings.Contains(rendered, "s3cret") || !strings.Contains(rendered, "••••••") {
			t.Errorf("the secret is not masked:\n%s", rendered)
		}

		tuitest.Golden(t, "input_secret_typing", rendered)

		model, quit := drive(t, model, enter())
		if !quit {
			t.Fatalf("enter did not finish the question")
		}

		answered := model.(prompt.Input)
		if answered.Canceled() || strings.Contains(answered.Render(), "s3cret") {
			t.Errorf("answered line leaks or is canceled:\n%s", answered.Render())
		}

		tuitest.Golden(t, "input_secret_answered", answered.Render())
	})

	t.Run("validation problems are shown and cleared by typing", func(t *testing.T) {
		t.Parallel()

		model, quit := drive(t, sized(), append(typed("abc"), enter())...)
		if quit {
			t.Fatalf("a short answer was accepted")
		}

		tuitest.Golden(t, "input_problem", model.(prompt.Input).Render())

		model, _ = drive(t, model, typed("d")...)
		if strings.Contains(model.(prompt.Input).Render(), "too short") {
			t.Errorf("the problem was not cleared by typing")
		}
	})

	t.Run("pasted text is taken without its line break", func(t *testing.T) {
		t.Parallel()

		model, _ := drive(t, sized(), tea.PasteMsg{Content: "  pasted-key\n"})
		if got := model.(prompt.Input).Value(); got != "pasted-key" {
			t.Errorf("value = %q, want pasted-key", got)
		}
	})

	t.Run("escape and ctrl+c cancel", func(t *testing.T) {
		t.Parallel()

		for _, key := range []tea.Msg{escape(), interrupt()} {
			model, quit := drive(t, sized(), key)
			if !quit || !model.(prompt.Input).Canceled() {
				t.Errorf("%v did not cancel", key)
			}
		}

		model, _ := drive(t, sized(), escape())
		tuitest.Golden(t, "input_canceled", model.(prompt.Input).Render())
	})

	t.Run("plain input echoes and long input keeps its end visible", func(t *testing.T) {
		t.Parallel()

		plain, _ := prompt.NewInput(tuitest.Theme(), prompt.InputOptions{Title: "Controller address", Initial: "https://"}).
			Update(tea.WindowSizeMsg{Width: 30, Height: 24})

		model, _ := drive(t, plain, typed("a-very-long-host-name.example.internal")...)

		rendered := model.(prompt.Input).Render()
		componenttest.AssertFits(t, rendered, 30)

		if !strings.Contains(tuitest.Strip(rendered), "example.internal") {
			t.Errorf("the end of the answer is not visible:\n%s", tuitest.Strip(rendered))
		}
	})
}

func TestSelect(t *testing.T) {
	t.Parallel()

	options := prompt.SelectOptions{
		Title:       "Which console do you want to manage?",
		Description: []string{"Each console gets its own context."},
		Choices: []prompt.Choice{
			{Label: "Dream Machine Pro Max", Detail: "UDM Pro Max, online"},
			{Label: "Lake House Gateway", Detail: "Cloud Gateway Ultra, offline"},
			{Label: "All consoles", Detail: "one context for each of the 2 consoles"},
		},
	}

	sized := func() tea.Model {
		model, _ := prompt.NewSelect(tuitest.Theme(), options).Update(tea.WindowSizeMsg{Width: width, Height: 24})

		return model
	}

	cases := []struct {
		name      string
		keys      []tea.Msg
		wantIndex int
		wantQuit  bool
		wantAbort bool
	}{
		{name: "enter picks the first", keys: []tea.Msg{enter()}, wantIndex: 0, wantQuit: true},
		{name: "down moves", keys: []tea.Msg{down(), enter()}, wantIndex: 1, wantQuit: true},
		{name: "up wraps to the last", keys: []tea.Msg{up(), enter()}, wantIndex: 2, wantQuit: true},
		{name: "down wraps to the first", keys: []tea.Msg{down(), down(), down(), enter()}, wantIndex: 0, wantQuit: true},
		{name: "vi keys move", keys: append(typed("jjk"), enter()), wantIndex: 1, wantQuit: true},
		{name: "moving alone does not finish", keys: []tea.Msg{down()}, wantIndex: 1},
		{name: "escape cancels", keys: []tea.Msg{down(), escape()}, wantIndex: 1, wantQuit: true, wantAbort: true},
		{name: "ctrl+c cancels", keys: []tea.Msg{interrupt()}, wantQuit: true, wantAbort: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			model, quit := drive(t, sized(), tc.keys...)

			selection := model.(prompt.Select)
			if selection.Index() != tc.wantIndex || quit != tc.wantQuit || selection.Canceled() != tc.wantAbort {
				t.Errorf("index %d quit %t canceled %t, want %d %t %t",
					selection.Index(), quit, selection.Canceled(), tc.wantIndex, tc.wantQuit, tc.wantAbort)
			}
		})
	}

	t.Run("goldens", func(t *testing.T) {
		t.Parallel()

		model, _ := drive(t, sized(), down())
		tuitest.Golden(t, "select_open", model.(prompt.Select).Render())

		model, _ = drive(t, model, enter())
		tuitest.Golden(t, "select_answered", model.(prompt.Select).Render())

		ascii, _ := prompt.NewSelect(tuitest.ASCIITheme(), options).Update(tea.WindowSizeMsg{Width: 40, Height: 24})
		componenttest.AssertFits(t, ascii.(prompt.Select).Render(), 40)
		tuitest.Golden(t, "select_narrow_ascii", ascii.(prompt.Select).Render())
	})

	t.Run("an empty list cannot be confirmed", func(t *testing.T) {
		t.Parallel()

		_, quit := drive(t, prompt.NewSelect(tuitest.Theme(), prompt.SelectOptions{Title: "Nothing"}), down(), enter())
		if quit {
			t.Errorf("an empty selection was confirmed")
		}
	})

	t.Run("the preselected entry is offered first", func(t *testing.T) {
		t.Parallel()

		preselected := options
		preselected.Selected = 1

		if got := prompt.NewSelect(tuitest.Theme(), preselected).Index(); got != 1 {
			t.Errorf("index = %d, want 1", got)
		}

		preselected.Selected = 9

		if got := prompt.NewSelect(tuitest.Theme(), preselected).Index(); got != 0 {
			t.Errorf("an out-of-range preselection gave index %d, want 0", got)
		}
	})
}

func TestConfirm(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		fallback   bool
		keys       []tea.Msg
		wantAnswer bool
		wantQuit   bool
		wantAbort  bool
	}{
		{name: "enter takes the default yes", fallback: true, keys: []tea.Msg{enter()}, wantAnswer: true, wantQuit: true},
		{name: "enter takes the default no", keys: []tea.Msg{enter()}, wantQuit: true},
		{name: "y answers yes", keys: typed("y"), wantAnswer: true, wantQuit: true},
		{name: "n answers no", fallback: true, keys: typed("n"), wantQuit: true},
		{name: "other keys are ignored", fallback: true, keys: typed("x"), wantAnswer: true},
		{name: "escape cancels", fallback: true, keys: []tea.Msg{escape()}, wantAnswer: true, wantQuit: true, wantAbort: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			model, quit := drive(t, prompt.NewConfirm(tuitest.Theme(), prompt.ConfirmOptions{Title: "Open the page?", Default: tc.fallback}), tc.keys...)

			confirm := model.(prompt.Confirm)
			if confirm.Answer() != tc.wantAnswer || quit != tc.wantQuit || confirm.Canceled() != tc.wantAbort {
				t.Errorf("answer %t quit %t canceled %t, want %t %t %t",
					confirm.Answer(), quit, confirm.Canceled(), tc.wantAnswer, tc.wantQuit, tc.wantAbort)
			}
		})
	}

	t.Run("goldens", func(t *testing.T) {
		t.Parallel()

		open, _ := prompt.NewConfirm(tuitest.Theme(), prompt.ConfirmOptions{
			Title: "Continue without verifying the certificate?",
			Description: []string{
				"The controller's TLS certificate is not trusted by this machine. That is normal for a console with its factory self-signed certificate.",
			},
		}).Update(tea.WindowSizeMsg{Width: width, Height: 24})

		componenttest.AssertFits(t, open.(prompt.Confirm).Render(), width)
		tuitest.Golden(t, "confirm_open", open.(prompt.Confirm).Render())

		answered, _ := drive(t, open, typed("y")...)
		tuitest.Golden(t, "confirm_answered", answered.(prompt.Confirm).Render())
	})
}

// The keys that move within the input line.
func left() tea.Msg   { return tea.KeyPressMsg{Code: tea.KeyLeft} }
func right() tea.Msg  { return tea.KeyPressMsg{Code: tea.KeyRight} }
func home() tea.Msg   { return tea.KeyPressMsg{Code: tea.KeyHome} }
func end() tea.Msg    { return tea.KeyPressMsg{Code: tea.KeyEnd} }
func remove() tea.Msg { return tea.KeyPressMsg{Code: tea.KeyDelete} }

// control returns the key press of ctrl plus a letter.
func control(letter rune) tea.Msg {
	return tea.KeyPressMsg{Code: letter, Mod: tea.ModCtrl}
}

// repeat returns a key press count times.
func repeat(key tea.Msg, count int) []tea.Msg {
	keys := make([]tea.Msg, 0, count)
	for range count {
		keys = append(keys, key)
	}

	return keys
}

func TestInputEditing(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		keys       []tea.Msg
		wantValue  string
		wantColumn int
	}{
		{name: "typing appends and the cursor follows", keys: typed("abc"), wantValue: "abc", wantColumn: 5},
		{name: "left moves before the last character", keys: append(typed("abc"), left()), wantValue: "abc", wantColumn: 4},
		{name: "typing inserts at the cursor", keys: append(append(typed("abd"), left()), typed("c")...), wantValue: "abcd", wantColumn: 5},
		{name: "left stops at the start", keys: append(typed("ab"), repeat(left(), 5)...), wantValue: "ab", wantColumn: 2},
		{name: "right stops at the end", keys: append(append(typed("ab"), left()), repeat(right(), 5)...), wantValue: "ab", wantColumn: 4},
		{name: "home and end jump", keys: append(append(typed("abc"), home()), typed("x")...), wantValue: "xabc", wantColumn: 3},
		{name: "end returns behind the text", keys: append(typed("abc"), home(), end()), wantValue: "abc", wantColumn: 5},
		{name: "ctrl+a and ctrl+e jump like home and end", keys: append(typed("abc"), control('a'), control('e'), control('a')), wantValue: "abc", wantColumn: 2},
		{name: "ctrl+b and ctrl+f move like the arrows", keys: append(typed("abc"), control('b'), control('b'), control('f')), wantValue: "abc", wantColumn: 4},
		{name: "backspace deletes before the cursor", keys: append(typed("abc"), left(), backspace()), wantValue: "ac", wantColumn: 3},
		{name: "backspace at the start does nothing", keys: append(typed("abc"), home(), backspace()), wantValue: "abc", wantColumn: 2},
		{name: "delete removes under the cursor", keys: append(typed("abc"), home(), remove()), wantValue: "bc", wantColumn: 2},
		{name: "delete at the end does nothing", keys: append(typed("abc"), remove()), wantValue: "abc", wantColumn: 5},
		{name: "ctrl+u deletes up to the cursor", keys: append(typed("abcd"), left(), control('u')), wantValue: "d", wantColumn: 2},
		{name: "ctrl+k deletes from the cursor", keys: append(typed("abcd"), left(), left(), control('k')), wantValue: "ab", wantColumn: 4},
		{name: "a paste lands at the cursor", keys: append(typed("ad"), left(), tea.PasteMsg{Content: "bc\n"}), wantValue: "abcd", wantColumn: 5},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			start, _ := prompt.NewInput(tuitest.Theme(), prompt.InputOptions{Title: "Controller address", Description: []string{"One line."}}).
				Update(tea.WindowSizeMsg{Width: width, Height: 24})

			model, _ := drive(t, start, tc.keys...)
			input := model.(prompt.Input)

			if input.Value() != tc.wantValue {
				t.Errorf("value = %q, want %q", input.Value(), tc.wantValue)
			}

			// The title and one line of description sit above the field.
			if column, row := input.CursorPosition(); column != tc.wantColumn || row != 2 {
				t.Errorf("cursor at column %d row %d, want column %d row 2", column, row, tc.wantColumn)
			}
		})
	}
}

func TestInputCursor(t *testing.T) {
	t.Parallel()

	sized := func(options prompt.InputOptions, columns int) tea.Model {
		model, _ := prompt.NewInput(tuitest.Theme(), options).Update(tea.WindowSizeMsg{Width: columns, Height: 24})

		return model
	}

	t.Run("the terminal's cursor sits at the insertion point", func(t *testing.T) {
		t.Parallel()

		model, _ := drive(t, sized(prompt.InputOptions{Title: "API key", Secret: true}, width), typed("s3cret")...)

		cursor := model.View().Cursor
		if cursor == nil {
			t.Fatalf("the open question hides the cursor")
		}

		// No description: the field is the second line. Two cells of marker,
		// then six mask characters.
		if cursor.X != 8 || cursor.Y != 1 || cursor.Shape != tea.CursorBar {
			t.Errorf("cursor = %+v, want column 8, row 1, a bar", *cursor)
		}

		lines := strings.Split(tuitest.Strip(model.(prompt.Input).Render()), "\n")
		if field := lines[cursor.Y]; field != "→ ••••••" {
			t.Errorf("the cursor's row is %q, want the field", field)
		}
	})

	t.Run("a wrapped description pushes the cursor's row down", func(t *testing.T) {
		t.Parallel()

		model := sized(prompt.InputOptions{
			Title:       "API key",
			Description: []string{"Paste the Site Manager API key. It is stored in your OS keychain, never in the configuration file.", "Second paragraph."},
		}, 40)

		_, row := model.(prompt.Input).CursorPosition()

		lines := strings.Split(tuitest.Strip(model.(prompt.Input).Render()), "\n")
		if !strings.HasPrefix(lines[row], "→") {
			t.Errorf("row %d is %q, want the field:\n%s", row, lines[row], strings.Join(lines, "\n"))
		}
	})

	t.Run("an empty field has the cursor at its start, over the placeholder", func(t *testing.T) {
		t.Parallel()

		cursor := sized(prompt.InputOptions{Title: "Controller address", Placeholder: "https://unifi.local"}, width).View().Cursor
		if cursor == nil || cursor.X != 2 || cursor.Y != 1 {
			t.Errorf("cursor = %+v, want column 2, row 1", cursor)
		}
	})

	t.Run("an initial value has the cursor behind it", func(t *testing.T) {
		t.Parallel()

		cursor := sized(prompt.InputOptions{Title: "Controller address", Initial: "https://"}, width).View().Cursor
		if cursor == nil || cursor.X != 10 {
			t.Errorf("cursor = %+v, want column 10", cursor)
		}
	})

	t.Run("long text scrolls and keeps the cursor on the line", func(t *testing.T) {
		t.Parallel()

		const narrow = 20

		model, _ := drive(t, sized(prompt.InputOptions{Title: "Address"}, narrow), typed("https://a-very-long-host.example.internal")...)

		for _, step := range []struct {
			name       string
			keys       []tea.Msg
			wantField  string
			wantColumn int
		}{
			{name: "at the end the end is visible", wantField: "→ …example.internal", wantColumn: 19},
			{name: "moving left within the window does not scroll", keys: repeat(left(), 3), wantField: "→ …example.internal", wantColumn: 16},
			{name: "home scrolls to the start", keys: []tea.Msg{home()}, wantField: "→ https://a-very-l…", wantColumn: 2},
			{name: "end scrolls back", keys: []tea.Msg{end()}, wantField: "→ …example.internal", wantColumn: 19},
		} {
			model, _ = drive(t, model, step.keys...)

			input := model.(prompt.Input)
			rendered := input.Render()
			componenttest.AssertFits(t, rendered, narrow)

			column, row := input.CursorPosition()
			if field := strings.Split(tuitest.Strip(rendered), "\n")[row]; field != step.wantField || column != step.wantColumn {
				t.Errorf("%s: field %q, cursor column %d; want %q, column %d", step.name, field, column, step.wantField, step.wantColumn)
			}

			if column >= narrow {
				t.Errorf("%s: the cursor left the line at column %d", step.name, column)
			}
		}
	})

	t.Run("an answered or dismissed question hides the cursor", func(t *testing.T) {
		t.Parallel()

		answered, _ := drive(t, sized(prompt.InputOptions{Title: "Address"}, width), append(typed("x"), enter())...)
		if answered.View().Cursor != nil {
			t.Errorf("the answered question still shows the cursor")
		}

		dismissed, _ := drive(t, sized(prompt.InputOptions{Title: "Address"}, width), escape())
		if dismissed.View().Cursor != nil {
			t.Errorf("the dismissed question still shows the cursor")
		}
	})

	t.Run("moving the cursor keeps a shown problem, typing clears it", func(t *testing.T) {
		t.Parallel()

		model, _ := drive(t, sized(prompt.InputOptions{Title: "Address"}, width), enter(), left())
		if !strings.Contains(model.(prompt.Input).Render(), "An answer is required.") {
			t.Errorf("moving the cursor cleared the problem")
		}

		// The problem sits below the field and must not move the cursor.
		if _, row := model.(prompt.Input).CursorPosition(); row != 1 {
			t.Errorf("cursor row = %d, want 1", row)
		}
	})
}

func TestSelectAndConfirmHideTheCursor(t *testing.T) {
	t.Parallel()

	selection := prompt.NewSelect(tuitest.Theme(), prompt.SelectOptions{Title: "Which?", Choices: []prompt.Choice{{Label: "one"}, {Label: "two"}}})
	if selection.View().Cursor != nil {
		t.Errorf("the selection shows the terminal's cursor")
	}

	moved, _ := drive(t, selection, down())
	if moved.View().Cursor != nil {
		t.Errorf("the selection shows the terminal's cursor after moving")
	}

	if prompt.NewConfirm(tuitest.Theme(), prompt.ConfirmOptions{Title: "Sure?"}).View().Cursor != nil {
		t.Errorf("the confirmation shows the terminal's cursor")
	}
}

// TestASCIIThemeDrawsOnlyASCII guards the ASCII glyph set: the goldens
// rendered with it must not hold a single non-ASCII rune.
func TestASCIIThemeDrawsOnlyASCII(t *testing.T) {
	t.Parallel()

	componenttest.AssertASCIIGoldens(t)
}
