package shell_test

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	unifimocks "github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	engine "github.com/spechtlabs/unifi-cli/pkg/shell"
	"github.com/spechtlabs/unifi-cli/pkg/shell/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	view "github.com/spechtlabs/unifi-cli/pkg/tui/views/shell"
)

// harness drives a model the way the bubbletea runtime does, but in one
// goroutine: it feeds messages, runs the returned commands to completion
// and collects what the model printed above the prompt.
type harness struct {
	t       *testing.T
	model   *view.Model
	shell   *engine.Shell
	backend *mocks.Backend
	printed []string
	quit    bool
	reports []error

	// hold keeps commands from running, to observe the model while a
	// command is in flight.
	hold    bool
	pending []tea.Cmd
}

// newHarness starts a model on the mock backend and runs its Init.
func newHarness(t *testing.T, options ...view.Option) *harness {
	t.Helper()

	backend := mocks.NewBackend()
	shell := engine.New(backend,
		engine.WithRenderer(view.NewRenderer(tuitest.Theme())),
		engine.WithClock(unifimocks.ReferenceTime),
		engine.WithVersion("0.4.0"),
	)

	current := &harness{t: t, shell: shell, backend: backend}

	options = append([]view.Option{
		view.WithPrinter(func(text string) tea.Cmd {
			return func() tea.Msg {
				current.printed = append(current.printed, ansi.Strip(text))
				return nil
			}
		}),
		view.WithErrorReporter(func(err error) { current.reports = append(current.reports, err) }),
	}, options...)

	current.model = view.NewModel(shell, tuitest.Theme(), options...)
	current.send(tea.WindowSizeMsg{Width: 100, Height: 30})
	current.run(current.model.Init())

	return current
}

// send delivers a message and runs what the model answers with.
func (current *harness) send(message tea.Msg) {
	current.t.Helper()

	_, command := current.model.Update(message)
	current.run(command)
}

// run executes a command and everything that follows from it.
func (current *harness) run(command tea.Cmd) {
	current.t.Helper()

	if command == nil {
		return
	}

	if current.hold {
		current.pending = append(current.pending, command)
		return
	}

	message := command()
	if message == nil {
		return
	}

	if _, isQuit := message.(tea.QuitMsg); isQuit {
		current.quit = true
		return
	}

	// Batches and sequences are slices of commands.
	if value := reflect.ValueOf(message); value.Kind() == reflect.Slice {
		for index := range value.Len() {
			if nested, isCommand := reflect.TypeAssert[tea.Cmd](value.Index(index)); isCommand {
				current.run(nested)
			}
		}

		return
	}

	current.send(message)
}

// release runs the commands held back while hold was set.
func (current *harness) release() {
	current.t.Helper()

	current.hold = false

	held := current.pending
	current.pending = nil

	for _, command := range held {
		current.run(command)
	}
}

// key presses a key given by its name, such as "enter", "ctrl+a" or "x".
func (current *harness) key(name string) {
	current.t.Helper()

	current.send(keyPress(name))
}

// keyPress builds the message of a key.
func keyPress(name string) tea.KeyPressMsg {
	special := map[string]rune{
		"enter": tea.KeyEnter, "tab": tea.KeyTab, "esc": tea.KeyEscape, "backspace": tea.KeyBackspace,
		"delete": tea.KeyDelete, "up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"home": tea.KeyHome, "end": tea.KeyEnd,
	}

	var mod tea.KeyMod

	for {
		switch {
		case strings.HasPrefix(name, "ctrl+"):
			mod |= tea.ModCtrl
			name = strings.TrimPrefix(name, "ctrl+")

			continue
		case strings.HasPrefix(name, "alt+"):
			mod |= tea.ModAlt
			name = strings.TrimPrefix(name, "alt+")

			continue
		case strings.HasPrefix(name, "shift+"):
			mod |= tea.ModShift
			name = strings.TrimPrefix(name, "shift+")

			continue
		}

		break
	}

	if code, isSpecial := special[name]; isSpecial {
		return tea.KeyPressMsg{Code: code, Mod: mod}
	}

	code := []rune(name)[0]
	if mod&(tea.ModCtrl|tea.ModAlt) != 0 {
		return tea.KeyPressMsg{Code: code, Mod: mod}
	}

	return tea.KeyPressMsg{Code: code, Text: name}
}

// typeText types text one character at a time.
func (current *harness) typeText(text string) {
	current.t.Helper()

	for _, char := range text {
		current.send(tea.KeyPressMsg{Code: char, Text: string(char)})
	}
}

// enter types a line and presses enter.
func (current *harness) enter(line string) {
	current.t.Helper()

	current.typeText(line)
	current.key("enter")
}

// screen returns what the model currently shows, without styling.
func (current *harness) screen() string {
	return tuitest.Strip(current.model.View().Content)
}

// firstLine returns the first line of the screen: the prompt with the line.
func (current *harness) firstLine() string {
	return strings.SplitN(current.screen(), "\n", 2)[0]
}

// output returns everything printed so far.
func (current *harness) output() string {
	return strings.Join(current.printed, "\n")
}

// expectLine fails unless the prompt line reads as wanted.
func (current *harness) expectLine(want string) {
	current.t.Helper()

	if got := current.firstLine(); got != want {
		current.t.Errorf("prompt line = %q, want %q", got, want)
	}
}

// expectCursor fails unless the cursor is at the wanted column.
func (current *harness) expectCursor(column int) {
	current.t.Helper()

	cursor := current.model.View().Cursor
	if cursor == nil {
		current.t.Fatalf("the view has no cursor")
	}

	if cursor.X != column || cursor.Y != 0 {
		current.t.Errorf("cursor at %d,%d, want %d,0", cursor.X, cursor.Y, column)
	}
}

func TestModelStartsWithBannerAndPrompt(t *testing.T) {
	current := newHarness(t, view.WithBanner("WELCOME"))

	if len(current.printed) != 1 || !strings.HasPrefix(current.printed[0], "WELCOME") {
		t.Errorf("printed at start = %q, want the banner", current.printed)
	}

	current.expectLine("home/Default>")
	current.expectCursor(len("home/Default> "))

	// The names behind completion were loaded in the background.
	if current.shell.Stale() {
		t.Errorf("Init did not refresh the names for completion")
	}

	if current.model.View().AltScreen {
		t.Errorf("the shell uses the alternate screen; its output must stay in the scrollback")
	}
}

func TestModelTypingAndEditing(t *testing.T) {
	cases := []struct {
		name   string
		typed  string
		keys   []string
		then   string
		want   string
		cursor int
	}{
		{name: "typing", typed: "show devices", want: "show devices", cursor: 12},
		{name: "blanks and upper case", typed: "show Devices ", want: "show Devices", cursor: 13},
		{name: "ctrl+a moves to the start", typed: "devices", keys: []string{"ctrl+a"}, then: "show ", want: "show devices", cursor: 5},
		{name: "home and end", typed: "ab", keys: []string{"home", "end"}, then: "c", want: "abc", cursor: 3},
		{name: "ctrl+e moves to the end", typed: "ab", keys: []string{"ctrl+a", "ctrl+e"}, then: "c", want: "abc", cursor: 3},
		{name: "left and right", typed: "shw", keys: []string{"left"}, then: "o", want: "show", cursor: 3},
		{name: "ctrl+b and ctrl+f", typed: "abc", keys: []string{"ctrl+b", "ctrl+b", "ctrl+f"}, then: "x", want: "abxc", cursor: 3},
		{name: "alt+b moves a word back", typed: "show int", keys: []string{"alt+b"}, then: "x", want: "show xint", cursor: 6},
		{name: "alt+f moves a word forward", typed: "show int", keys: []string{"ctrl+a", "alt+f"}, then: "x", want: "showx int", cursor: 5},
		{name: "backspace", typed: "showw", keys: []string{"backspace"}, want: "show", cursor: 4},
		{name: "delete", typed: "sshow", keys: []string{"ctrl+a", "delete"}, want: "show", cursor: 0},
		{name: "ctrl+w deletes a word", typed: "show interfaces", keys: []string{"ctrl+w"}, want: "show", cursor: 5},
		{name: "ctrl+u deletes to the start", typed: "show int", keys: []string{"left", "left", "left", "ctrl+u"}, want: "int", cursor: 0},
		{name: "ctrl+k deletes to the end", typed: "show int", keys: []string{"alt+b", "ctrl+k"}, want: "show", cursor: 5},
		{name: "ctrl+d deletes forward on a line with text", typed: "show", keys: []string{"ctrl+a", "ctrl+d"}, want: "how", cursor: 0},
		{name: "unknown control keys are ignored", typed: "show", keys: []string{"ctrl+t", "alt+x", "esc"}, want: "show", cursor: 4},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			current := newHarness(t)
			current.typeText(tc.typed)

			for _, name := range tc.keys {
				current.key(name)
			}

			current.typeText(tc.then)
			current.expectLine("home/Default> " + tc.want)
			current.expectCursor(len("home/Default> ") + tc.cursor)

			if current.quit || len(current.printed) != 0 {
				t.Errorf("editing printed %q or quit=%v", current.printed, current.quit)
			}
		})
	}
}

func TestModelRunsCommands(t *testing.T) {
	current := newHarness(t)

	current.enter("show version")

	if len(current.printed) != 2 {
		t.Fatalf("printed %d blocks, want the echoed line and the output: %q", len(current.printed), current.printed)
	}

	if current.printed[0] != "home/Default> show version" {
		t.Errorf("echo = %q", current.printed[0])
	}

	if !strings.Contains(current.printed[1], "10.0.160") {
		t.Errorf("output = %q", current.printed[1])
	}

	current.expectLine("home/Default>")

	// An empty line just moves on, like in any shell.
	current.key("enter")

	if len(current.printed) != 3 || current.printed[2] != "home/Default> " {
		t.Errorf("an empty line printed %q", current.printed[2:])
	}

	// A mode change shows in the next prompt.
	current.enter("conf t")
	current.expectLine("home/Default(config)#")

	current.enter("int Core NAS")
	current.expectLine("home/Default(config-if:Core Switch/NAS)#")

	// An error is printed with its caret below the echoed line.
	current.enter("poe sideways")

	echoed := "home/Default(config-if:Core Switch/NAS)# poe sideways"
	caret := strings.Repeat(" ", strings.Index(echoed, "sideways")) + "^"

	last := current.printed[len(current.printed)-2:]
	if last[0] != echoed || !strings.HasPrefix(last[1], caret+"\n% Invalid input") {
		t.Errorf("error printed as %q, want the echo and a caret below the word", last)
	}

	current.enter("poe off")

	patches := 0

	for _, call := range current.backend.Controller.Calls() {
		if call.Method == unifimocks.MethodSetPort {
			patches++
		}
	}

	if patches != 1 {
		t.Errorf("SetPort calls = %d, want 1", patches)
	}

	if !strings.Contains(current.output(), "✓ Core Switch port 3 (NAS): PoE off.") {
		t.Errorf("the confirmation was not printed:\n%s", current.output())
	}

	// ctrl+z returns to exec mode.
	current.key("ctrl+z")
	current.expectLine("home/Default>")

	// In exec mode it does nothing.
	before := len(current.printed)
	current.key("ctrl+z")

	if len(current.printed) != before {
		t.Errorf("ctrl+z in exec mode printed something")
	}
}

func TestModelQuits(t *testing.T) {
	cases := []struct {
		name  string
		setup []string
		quit  func(current *harness)
	}{
		{name: "exit", quit: func(current *harness) { current.enter("exit") }},
		{name: "quit", quit: func(current *harness) { current.enter("quit") }},
		{name: "ctrl+d on an empty line", quit: func(current *harness) { current.key("ctrl+d") }},
		{name: "ctrl+d in a sub-mode", setup: []string{"conf t", "int Core NAS"}, quit: func(current *harness) { current.key("ctrl+d") }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			current := newHarness(t)

			for _, line := range tc.setup {
				current.enter(line)
			}

			tc.quit(current)

			if !current.quit {
				t.Fatalf("the program did not quit")
			}

			if screen := current.screen(); screen != "" {
				t.Errorf("the prompt is still shown after quitting: %q", screen)
			}
		})
	}
}

// Leaving the shell never applies anything: staged changes are discarded
// with a notice, whatever key or command ends the session.
func TestModelLeavingDiscardsStagedChanges(t *testing.T) {
	leaves := map[string]func(current *harness){
		"ctrl+d": func(current *harness) { current.key("ctrl+d") },
		"quit":   func(current *harness) { current.enter("quit") },
		"exit":   func(current *harness) { current.enter("exit") },
		"end":    func(current *harness) { current.enter("end") },
		"ctrl+z": func(current *harness) { current.key("ctrl+z") },
	}

	for name, leave := range leaves {
		t.Run(name, func(t *testing.T) {
			current := newHarness(t)
			current.enter("conf t")
			current.enter("network IoT")
			current.enter("vlan 33")
			current.expectLine("home/Default(config-network:IoT*)#")

			leave(current)

			if !strings.Contains(current.output(), "Discarded 1 staged change of the network \"IoT\". Use `commit` to apply.") {
				t.Errorf("leaving did not say that the change was discarded:\n%s", current.output())
			}

			for _, call := range current.backend.Controller.Calls() {
				if call.Method == unifimocks.MethodUpdateResource || call.Method == unifimocks.MethodCreateResource {
					t.Errorf("leaving with %s called %s", name, call.Method)
				}
			}
		})
	}
}

func TestModelClearCommand(t *testing.T) {
	current := newHarness(t)

	current.typeText("clear")

	_, command := current.model.Update(keyPress("enter"))

	cleared := false

	var visit func(command tea.Cmd)

	visit = func(command tea.Cmd) {
		if command == nil {
			return
		}

		message := command()
		if message == nil {
			return
		}

		if reflect.TypeOf(message) == reflect.TypeOf(tea.ClearScreen()) {
			cleared = true
			return
		}

		if value := reflect.ValueOf(message); value.Kind() == reflect.Slice {
			for index := range value.Len() {
				if nested, isCommand := reflect.TypeAssert[tea.Cmd](value.Index(index)); isCommand {
					visit(nested)
				}
			}

			return
		}

		_, next := current.model.Update(message)
		visit(next)
	}

	visit(command)

	if !cleared {
		t.Errorf("the `clear` command did not clear the screen")
	}

	current.expectLine("home/Default>")
}

func TestModelQuestionMark(t *testing.T) {
	current := newHarness(t)

	current.typeText("show fire")
	current.typeText("?")

	// The help is printed at once, and the line stays as it was.
	if len(current.printed) != 2 || current.printed[0] != "home/Default> show fire?" {
		t.Fatalf("printed %q, want the line with a question mark and the listing", current.printed)
	}

	if !strings.Contains(current.printed[1], "firewall") || !strings.Contains(current.printed[1], "Zone-based firewall") {
		t.Errorf("listing = %q", current.printed[1])
	}

	current.expectLine("home/Default> show fire")

	current.typeText("wall ?")

	if listing := current.printed[len(current.printed)-1]; !strings.Contains(listing, "zones") || !strings.Contains(listing, "policies") {
		t.Errorf("listing after `show firewall ` = %q", listing)
	}

	// Help in the middle of a line answers for the text before the cursor.
	current.key("ctrl+u")
	current.typeText("show version")
	current.key("alt+b")
	current.typeText("?")

	if listing := current.printed[len(current.printed)-1]; !strings.Contains(listing, "clients") || !strings.Contains(listing, "version") {
		t.Errorf("listing in the middle of the line = %q", listing)
	}

	current.expectLine("home/Default> show version")

	// Nothing was executed.
	for _, call := range current.backend.Controller.Calls() {
		if call.Method == unifimocks.MethodInfo {
			t.Errorf("the question mark ran the command")
		}
	}
}

func TestModelQuestionMarkInsideQuotes(t *testing.T) {
	current := newHarness(t)
	current.enter("conf t")
	current.enter("int Core NAS")

	before := len(current.printed)

	current.typeText(`description "Why?`)

	if len(current.printed) != before {
		t.Fatalf("a question mark inside quotes asked for help: %q", current.printed[before:])
	}

	current.typeText(`"`)
	current.key("enter")

	if !strings.Contains(current.output(), `renamed to "Why?".`) {
		t.Errorf("the port was not renamed to a name with a question mark:\n%s", current.output())
	}
}

func TestModelTabCompletion(t *testing.T) {
	current := newHarness(t)

	// One candidate completes inline, with a blank to go on typing.
	current.typeText("sh")
	current.key("tab")
	current.expectLine("home/Default> show")
	current.expectCursor(len("home/Default> show "))

	current.typeText("ver")
	current.key("tab")
	current.expectCursor(len("home/Default> show version "))

	if strings.Contains(current.screen(), "\n") {
		t.Errorf("a single candidate opened the menu:\n%s", current.screen())
	}

	// Names with blanks are completed quoted.
	current.key("ctrl+u")
	current.typeText("reload co")
	current.key("tab")
	current.expectLine(`home/Default> reload "Core Switch"`)

	// Nothing to complete changes nothing.
	current.key("ctrl+u")
	current.typeText("bogus ")
	current.key("tab")
	current.expectLine("home/Default> bogus")
}

func TestModelTabMenu(t *testing.T) {
	current := newHarness(t)
	current.enter("conf t")
	current.enter("int Core NAS")

	prompt := "home/Default(config-if:Core Switch/NAS)# "

	current.typeText("poe ")
	current.key("tab")

	// Several candidates open the menu below the prompt and leave the line.
	screen := current.screen()
	for _, want := range []string{"auto", "off", "passthrough", "24v", "cycle", "Deliver no power"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the menu lacks %q:\n%s", want, screen)
		}
	}

	current.expectLine(prompt + "poe")

	// Tab cycles through the candidates and puts each on the line.
	current.key("tab")
	current.expectLine(prompt + "poe auto")

	if !strings.Contains(current.screen(), "→ auto") {
		t.Errorf("the selected candidate is not marked:\n%s", current.screen())
	}

	current.key("tab")
	current.expectLine(prompt + "poe off")

	current.key("shift+tab")
	current.expectLine(prompt + "poe auto")

	current.key("shift+tab")
	current.expectLine(prompt + "poe cycle")

	current.key("tab")
	current.expectLine(prompt + "poe auto")

	// Any other key closes the menu and keeps the candidate.
	current.key("tab")
	current.key("enter")

	if strings.Contains(current.screen(), "passthrough") {
		t.Errorf("the menu is still open after enter:\n%s", current.screen())
	}

	if !strings.Contains(current.output(), "PoE off.") {
		t.Errorf("the selected candidate was not run:\n%s", current.output())
	}
}

func TestModelTabCompletesTheCommonPrefix(t *testing.T) {
	current := newHarness(t)

	current.typeText("show running-config Fi")
	current.key("tab")

	// FirewallGroup, FirewallPolicy and FirewallZone share "Firewall".
	current.expectLine("home/Default> show running-config Firewall")

	if !strings.Contains(current.screen(), "FirewallZone") {
		t.Errorf("the menu did not open:\n%s", current.screen())
	}

	current.typeText("Z")

	if strings.Contains(current.screen(), "FirewallGroup") {
		t.Errorf("typing did not close the menu:\n%s", current.screen())
	}

	current.key("tab")
	current.expectCursor(len("home/Default> show running-config FirewallZone "))
}

func TestModelHistory(t *testing.T) {
	current := newHarness(t)
	current.enter("show version")
	current.enter("show sites")
	current.enter("show history")

	current.typeText("draft")

	current.key("up")
	current.expectLine("home/Default> show history")

	current.key("up")
	current.expectLine("home/Default> show sites")

	current.key("ctrl+p")
	current.expectLine("home/Default> show version")

	// The oldest line is the end of the road.
	current.key("up")
	current.expectLine("home/Default> show version")

	current.key("down")
	current.expectLine("home/Default> show sites")

	current.key("ctrl+n")
	current.key("down")

	// Past the newest line, the line being typed comes back.
	current.expectLine("home/Default> draft")

	current.key("down")
	current.expectLine("home/Default> draft")

	// A recalled line can be edited and run.
	current.key("ctrl+u")
	current.key("up")
	current.key("up")
	current.key("ctrl+w")
	current.typeText("version")
	current.key("enter")

	if last := current.printed[len(current.printed)-1]; !strings.Contains(last, "10.0.160") {
		t.Errorf("the edited history line did not run: %q", last)
	}
}

func TestModelReverseSearch(t *testing.T) {
	current := newHarness(t)
	current.enter("show version")
	current.enter("show sites")
	current.enter("conf t")
	current.enter("end")

	current.typeText("draft")
	current.key("ctrl+r")
	current.expectLine("(reverse-i-search)`': draft")

	current.typeText("sho")
	current.expectLine("(reverse-i-search)`sho': show sites")

	// ctrl+r again finds the next older match.
	current.key("ctrl+r")
	current.expectLine("(reverse-i-search)`sho': show version")

	// Without an older match the line stays.
	current.key("ctrl+r")
	current.expectLine("(reverse-i-search)`sho': show version")

	// Backspace widens the search again, from the newest line.
	current.key("backspace")
	current.key("backspace")
	current.expectLine("(reverse-i-search)`s': show sites")

	// Escape gives the typed line back.
	current.key("esc")
	current.expectLine("home/Default> draft")

	// Enter runs the found line.
	current.key("ctrl+r")
	current.typeText("ver")
	current.key("enter")

	if last := current.printed[len(current.printed)-1]; !strings.Contains(last, "10.0.160") {
		t.Errorf("the found line did not run: %q", last)
	}

	// Any editing key accepts the found line for editing.
	current.key("ctrl+r")
	current.typeText("sites")
	current.key("ctrl+a")
	current.expectLine("home/Default> show sites")
	current.expectCursor(len("home/Default> "))
}

func TestModelCtrlC(t *testing.T) {
	current := newHarness(t)

	// On a line with text it drops the line and leaves it in the scrollback.
	current.typeText("reload Core")
	current.key("ctrl+c")
	current.expectLine("home/Default>")

	if len(current.printed) != 1 || current.printed[0] != "home/Default> reload Core^C" {
		t.Errorf("printed %q", current.printed)
	}

	// Once on an empty line does nothing visible; twice hints how to leave.
	current.key("ctrl+c")

	if strings.Contains(current.screen(), "ctrl+d") {
		t.Errorf("the hint showed after one ctrl+c:\n%s", current.screen())
	}

	current.key("ctrl+c")

	if !strings.Contains(current.screen(), "Press ctrl+d or type `exit` to leave the shell.") {
		t.Errorf("the hint is missing after two ctrl+c:\n%s", current.screen())
	}

	if current.quit {
		t.Fatalf("ctrl+c quit the shell")
	}

	// The next key takes the hint away.
	current.typeText("s")

	if strings.Contains(current.screen(), "ctrl+d") {
		t.Errorf("the hint stays after typing:\n%s", current.screen())
	}
}

func TestModelConfirmation(t *testing.T) {
	cases := []struct {
		name    string
		answer  func(current *harness)
		actions int
		output  string
	}{
		{name: "enter confirms", answer: func(current *harness) { current.key("enter") }, actions: 1, output: "Core Switch is restarting."},
		{name: "y confirms", answer: func(current *harness) { current.enter("y") }, actions: 1, output: "Core Switch is restarting."},
		{name: "n cancels", answer: func(current *harness) { current.enter("n") }, output: "Canceled, nothing was changed."},
		{name: "ctrl+c cancels", answer: func(current *harness) { current.key("ctrl+c") }, output: "Canceled, nothing was changed."},
		{name: "ctrl+d cancels", answer: func(current *harness) { current.key("ctrl+d") }, output: "Canceled, nothing was changed."},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			current := newHarness(t)
			current.enter("reload Core")
			current.expectLine(`Proceed with reload of "Core Switch"? Its clients lose their connection. [confirm]`)

			// A question mark is an answer here, not a request for help.
			before := len(current.printed)
			current.typeText("?")
			current.key("backspace")

			if len(current.printed) != before {
				t.Errorf("a question mark at the confirmation printed help")
			}

			tc.answer(current)

			actions := 0

			for _, call := range current.backend.Controller.Calls() {
				if call.Method == unifimocks.MethodDeviceAction {
					actions++
				}
			}

			if actions != tc.actions {
				t.Errorf("device actions = %d, want %d", actions, tc.actions)
			}

			if !strings.Contains(current.output(), tc.output) {
				t.Errorf("output lacks %q:\n%s", tc.output, current.output())
			}

			if current.quit {
				t.Errorf("answering quit the shell")
			}

			current.expectLine("home/Default>")
		})
	}
}

func TestModelWhileRunning(t *testing.T) {
	current := newHarness(t)

	canceled := false

	current.backend.Controller.DevicesFunc = func(ctx context.Context, _ api.Site) ([]api.Device, humane.Error) {
		canceled = ctx.Err() != nil
		if canceled {
			return nil, humane.New("The request was canceled.", "Try again.")
		}

		return nil, nil
	}

	current.typeText("show devices")
	current.hold = true
	current.key("enter")

	// While the command runs, the prompt gives way to a spinner.
	if screen := current.screen(); !strings.Contains(screen, "working, ctrl+c cancels") || strings.Contains(screen, "home/Default>") {
		t.Errorf("screen while running:\n%s", screen)
	}

	if current.model.View().Cursor != nil {
		t.Errorf("the cursor is shown while a command runs")
	}

	// A resize is remembered and ctrl+c cancels the command.
	current.hold = false
	current.send(tea.WindowSizeMsg{Width: 60, Height: 20})
	current.key("ctrl+c")
	current.release()

	if !canceled {
		t.Errorf("ctrl+c did not cancel the command's context")
	}

	if !strings.Contains(current.output(), "% The command was interrupted.") {
		t.Errorf("the interruption was not reported:\n%s", current.output())
	}

	current.expectLine("home/Default>")
}

func TestModelTypeAhead(t *testing.T) {
	current := newHarness(t)

	// Keys typed while a command runs are kept and handled afterwards, in
	// order: the rest of this line, enter, and the beginning of the next.
	current.typeText("show version")
	current.hold = true
	current.key("enter")
	current.hold = false

	current.typeText("show sites")
	current.key("enter")
	current.typeText("sh")
	current.expectLine("⠋ working, ctrl+c cancels")

	current.release()

	output := current.output()
	version := strings.Index(output, "10.0.160")
	sites := strings.Index(output, "Lake House")

	if version < 0 || sites < 0 || sites < version {
		t.Errorf("the commands typed ahead did not run in order:\n%s", output)
	}

	current.expectLine("home/Default> sh")

	// ctrl+c while a command runs also drops what was typed ahead.
	current.key("ctrl+u")
	current.typeText("show version")
	current.hold = true
	current.key("enter")
	current.hold = false

	current.typeText("reload Core")
	current.key("enter")
	current.key("ctrl+c")
	current.release()

	current.expectLine("home/Default>")

	if current.shell.Pending() {
		t.Errorf("a command typed ahead ran although ctrl+c was pressed after it")
	}
}

func TestModelPaste(t *testing.T) {
	current := newHarness(t)

	// Pasted text without a line break lands on the line.
	current.typeText("show ")
	current.send(tea.PasteMsg{Content: "version"})
	current.expectLine("home/Default> show version")
	current.key("ctrl+u")

	// A pasted block runs line by line, like a pasted configuration.
	current.send(tea.PasteMsg{Content: "conf t\r\ninterface 'Core Switch' NAS\n  poe auto\n  description Storage\nend\nshow int"})

	output := current.output()
	for _, want := range []string{
		"home/Default> conf t",
		"home/Default(config)# interface 'Core Switch' NAS",
		"home/Default(config-if:Core Switch/NAS)#   poe auto",
		"PoE auto.",
		`renamed to "Storage".`,
		"home/Default(config-if:Core Switch/Storage)# end",
		"home/Default> show int",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("the pasted block did not print %q:\n%s", want, output)
		}
	}

	current.expectLine("home/Default>")

	// A failing line stops the rest of the block.
	current.send(tea.PasteMsg{Content: "conf t\nbogus\ndevice Core\n"})
	current.expectLine("home/Default(config)#")

	if strings.Contains(current.output(), "device Core") {
		t.Errorf("lines after a failing one were run:\n%s", current.output())
	}
}

func TestModelClearScreen(t *testing.T) {
	current := newHarness(t)
	current.typeText("show")

	_, command := current.model.Update(keyPress("ctrl+l"))
	if command == nil {
		t.Fatalf("ctrl+l did nothing")
	}

	if got, want := reflect.TypeOf(command()), reflect.TypeOf(tea.ClearScreen()); got != want {
		t.Errorf("ctrl+l produced %v, want %v", got, want)
	}

	current.expectLine("home/Default> show")
}

func TestModelRefreshesAfterChanges(t *testing.T) {
	current := newHarness(t)
	current.enter("conf t")
	current.enter("int Core NAS")
	current.enter("description Storage")

	// The rename was followed by a background refresh, so completion
	// already knows the new name.
	if current.shell.Stale() {
		t.Errorf("the names were not refreshed after a change")
	}

	current.typeText("do show interfaces Core Sto")
	current.key("tab")
	current.expectLine("home/Default(config-if:Core Switch/Storage)# do show interfaces Core Storage")
}

func TestModelReportsBackgroundFailures(t *testing.T) {
	current := newHarness(t)

	// A change makes the device names outdated, and the refresh that
	// follows fails. That must reach the reporter, never the prompt.
	current.backend.Controller.DeviceActionFunc = func(context.Context, api.Site, api.Device, api.DeviceAction) humane.Error {
		current.backend.Controller.Err = humane.New("The controller is unreachable.", "Check the cable.")
		return nil
	}

	current.enter("locate Core")

	printed := len(current.printed)

	if len(current.reports) != 1 {
		t.Fatalf("reported %d background failures, want 1", len(current.reports))
	}

	if len(current.printed) != printed {
		t.Errorf("a background failure was printed above the prompt: %q", current.printed[printed:])
	}

	for _, line := range current.printed {
		if strings.Contains(line, "names for completion") {
			t.Errorf("the refresh failure was printed above the prompt: %q", line)
		}
	}

	current.expectLine("home/Default>")
}

func TestProgramEndToEnd(t *testing.T) {
	backend := mocks.NewBackend()
	shell := engine.New(backend,
		engine.WithRenderer(view.NewRenderer(tuitest.Theme())),
		engine.WithClock(unifimocks.ReferenceTime),
		engine.WithVersion("0.4.0"),
	)

	// The keys a user types: a command, a mode change, a configuration
	// command, and ctrl+d to leave.
	input := strings.NewReader("show version\rconf t\rint Core NAS\rpoe auto\r\x04")

	// The program writes from its renderer and from its print-above path at
	// the same time, which a terminal tolerates and a bare buffer does not.
	output := &lockedBuffer{}

	program := tea.NewProgram(view.NewModel(shell, tuitest.Theme(), view.WithBanner("WELCOME")),
		tea.WithContext(t.Context()),
		tea.WithInput(input),
		tea.WithOutput(output),
		tea.WithWindowSize(100, 30),
		tea.WithoutSignals(),
	)

	done := make(chan error, 1)

	go func() {
		_, runErr := program.Run()
		done <- runErr
	}()

	select {
	case runErr := <-done:
		if runErr != nil {
			t.Fatalf("the program failed: %v", runErr)
		}
	case <-time.After(20 * time.Second):
		program.Kill()
		t.Fatalf("the program did not quit on ctrl+d; output so far:\n%s", ansi.Strip(output.String()))
	}

	printed := ansi.Strip(output.String())
	for _, want := range []string{"WELCOME", "10.0.160", "Enter configuration commands", "Core Switch port 3 (NAS): PoE auto."} {
		if !strings.Contains(printed, want) {
			t.Errorf("the terminal never showed %q:\n%s", want, printed)
		}
	}

	patches := 0

	for _, call := range backend.Controller.Calls() {
		if call.Method == unifimocks.MethodSetPort {
			patches++
		}
	}

	if patches != 1 {
		t.Errorf("SetPort calls = %d, want 1", patches)
	}
}

// lockedBuffer is a bytes.Buffer that several goroutines may write to.
type lockedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

// Write appends to the buffer.
func (locked *lockedBuffer) Write(data []byte) (int, error) {
	locked.mu.Lock()
	defer locked.mu.Unlock()

	return locked.buffer.Write(data)
}

// String returns everything written so far.
func (locked *lockedBuffer) String() string {
	locked.mu.Lock()
	defer locked.mu.Unlock()

	return locked.buffer.String()
}

func TestModelWithoutEngineQuits(t *testing.T) {
	model := view.NewModel(nil, tuitest.Theme())

	command := model.Init()
	if command == nil {
		t.Fatalf("a model without an engine does not quit")
	}

	if _, isQuit := command().(tea.QuitMsg); !isQuit {
		t.Errorf("Init returned %T, want a quit", command())
	}

	if _, update := model.Update(keyPress("enter")); update == nil {
		t.Errorf("Update on a model without an engine does not quit")
	}

	if content := model.View().Content; content != "" {
		t.Errorf("a model without an engine shows %q", content)
	}
}

func TestModelCursorPosition(t *testing.T) {
	const prompt = len("home/Default> ")

	cases := []struct {
		name  string
		width int
		setup []string
		typed string
		keys  []string
		x     int
		y     int
	}{
		{name: "empty line", width: 100, x: prompt, y: 0},
		{name: "end of the text", width: 100, typed: "show devices", x: prompt + 12, y: 0},
		{name: "start of the text after ctrl+a", width: 100, typed: "show devices", keys: []string{"ctrl+a"}, x: prompt, y: 0},
		{name: "start of the last word after alt+b", width: 100, typed: "show devices", keys: []string{"alt+b"}, x: prompt + 5, y: 0},
		{name: "after an umlaut", width: 100, typed: "block Bürofläche", x: prompt + 16, y: 0},
		{name: "after wide characters", width: 100, typed: "block 会議室", x: prompt + 6 + 6, y: 0},
		{name: "inside wide characters", width: 100, typed: "block 会議室", keys: []string{"left"}, x: prompt + 6 + 4, y: 0},
		{name: "after an emoji", width: 100, typed: "block 📱x", x: prompt + 6 + 3, y: 0},
		{name: "menu open below the prompt", width: 100, typed: "s", keys: []string{"tab"}, x: prompt + 1, y: 0},
		{name: "menu open with a candidate selected", width: 100, typed: "s", keys: []string{"tab", "tab"}, x: prompt + 4, y: 0},
		{name: "wrapped onto the second row", width: 30, typed: "show clients network=Trusted", x: prompt + 28 - 30, y: 1},
		{name: "wrapped onto the third row", width: 20, typed: "show clients network=Trusted type=WIRED", x: (prompt + 39) % 20, y: 2},
		{name: "wrapped with the cursor back on the first row", width: 30, typed: "show clients network=Trusted", keys: []string{"ctrl+a"}, x: prompt, y: 0},
		{name: "exactly at the right edge", width: 30, typed: "show clients nas", x: 0, y: 1},
		{name: "a wide character that does not fit the row", width: 21, typed: "block 会議室", x: 6, y: 1},
		{name: "a long prompt of a sub-mode", width: 100, setup: []string{"conf t", "int Core NAS"}, typed: "poe", x: len("home/Default(config-if:Core Switch/NAS)# poe"), y: 0},
		{name: "a prompt that wraps by itself", width: 30, setup: []string{"conf t", "int Core NAS"}, typed: "poe", x: len("home/Default(config-if:Core Switch/NAS)# poe") - 30, y: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			current := newHarness(t)
			current.send(tea.WindowSizeMsg{Width: tc.width, Height: 24})

			for _, line := range tc.setup {
				current.enter(line)
			}

			current.typeText(tc.typed)

			for _, name := range tc.keys {
				current.key(name)
			}

			view := current.model.View()
			if view.Cursor == nil {
				t.Fatalf("the view has no cursor")
			}

			if view.Cursor.X != tc.x || view.Cursor.Y != tc.y {
				t.Errorf("cursor at column %d, row %d; want column %d, row %d\n%s", view.Cursor.X, view.Cursor.Y, tc.x, tc.y, current.screen())
			}

			// The cursor must lie inside the view, or the terminal clamps it.
			rows := strings.Split(ansi.Strip(view.Content), "\n")
			if view.Cursor.Y >= len(rows) || view.Cursor.X >= tc.width {
				t.Errorf("cursor at %d,%d is outside a view of %d rows and %d columns", view.Cursor.X, view.Cursor.Y, len(rows), tc.width)
			}

			// The text left of the cursor on its row is what the view shows
			// there: the cursor sits right behind it.
			if row := rows[view.Cursor.Y]; ansi.StringWidth(row) < view.Cursor.X {
				t.Errorf("row %q is shorter than the cursor's column %d", row, view.Cursor.X)
			}
		})
	}
}

func TestModelCursorIsHiddenWhileRunning(t *testing.T) {
	current := newHarness(t)

	current.typeText("show version")
	current.hold = true
	current.key("enter")

	if current.model.View().Cursor != nil {
		t.Errorf("the cursor is shown next to the spinner")
	}

	current.release()
	current.expectCursor(len("home/Default> "))
}

func TestModelRepaintsAfterPrinting(t *testing.T) {
	current := newHarness(t, view.WithBanner("WELCOME"))

	// Printing above the prompt leaves the terminal's cursor in the first
	// column, and the renderer only places it again for a view that differs
	// from the last one. The prompt looks the same before and after a
	// print, so the view must still differ, invisibly.
	idle := current.model.View()

	if ansi.Strip(idle.Content) != "home/Default> " {
		t.Fatalf("the idle view shows %q", ansi.Strip(idle.Content))
	}

	if idle.Content == view.Prompt(tuitest.Theme(), current.shell.Prompt()) {
		t.Errorf("after the banner the view is the bare prompt: the renderer would leave the cursor in column 0")
	}

	previous := idle.Content

	for _, action := range []func(){
		func() { current.key("enter") },
		func() { current.enter("show version") },
		func() { current.typeText("?"); current.key("ctrl+u") },
		func() { current.typeText("x"); current.key("ctrl+c") },
		func() { current.enter("bogus") },
	} {
		action()

		after := current.model.View()
		if ansi.Strip(after.Content) != "home/Default> " {
			t.Fatalf("the view shows %q", ansi.Strip(after.Content))
		}

		if after.Content == previous {
			t.Errorf("the view after printing equals the one before: the cursor would stay in column 0")
		}

		if after.Cursor == nil || after.Cursor.X != len("home/Default> ") {
			t.Errorf("cursor = %+v", after.Cursor)
		}

		previous = after.Content
	}
}

func TestModelLongLinesWrap(t *testing.T) {
	current := newHarness(t)
	current.send(tea.WindowSizeMsg{Width: 30, Height: 10})

	current.typeText("show clients network=Trusted type=WIRED")

	cursor := current.model.View().Cursor
	total := len("home/Default> show clients network=Trusted type=WIRED")

	if cursor.Y != total/30 || cursor.X != total%30 {
		t.Errorf("cursor at %d,%d, want %d,%d on a wrapped line", cursor.X, cursor.Y, total%30, total/30)
	}

	for line := range strings.SplitSeq(current.screen(), "\n") {
		if len(line) > 30 {
			t.Errorf("line %q is wider than the terminal", line)
		}
	}
}
