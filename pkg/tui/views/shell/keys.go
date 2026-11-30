package shell

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/spechtlabs/unifi-cli/pkg/shell"
)

// keyInterrupt is the key that cancels: the running command, the line, or
// the search.
const keyInterrupt = "ctrl+c"

// key handles a key press.
func (model *Model) key(message tea.KeyPressMsg) tea.Cmd {
	name := message.String()

	if model.running {
		model.keyWhileRunning(name, message)
		return nil
	}

	if name != keyInterrupt {
		model.interrupts = 0
		model.hint = ""
	}

	if model.search.active {
		return model.searchKey(name, message)
	}

	if name == "tab" || name == "shift+tab" {
		return model.complete(name == "shift+tab")
	}

	model.closeMenu()

	if command, handled := model.control(name); handled {
		return command
	}

	if model.edit(name) {
		return nil
	}

	return model.typed(message)
}

// keyWhileRunning handles a key pressed while a command runs: ctrl+c
// cancels the command and everything queued behind it; every other key is
// kept and handled once the command is done, so typing ahead works as in
// any shell.
func (model *Model) keyWhileRunning(name string, message tea.KeyPressMsg) {
	if name != keyInterrupt {
		model.ahead = append(model.ahead, message)
		return
	}

	model.queue = nil
	model.ahead = nil

	if model.cancel != nil {
		model.cancel()
	}
}

// replay handles the keys typed while a command ran, up to the first one
// that starts another command; the rest stays for after that one.
func (model *Model) replay() []tea.Cmd {
	commands := []tea.Cmd{}

	for len(model.ahead) > 0 && !model.running && !model.quitting {
		next := model.ahead[0]
		model.ahead = model.ahead[1:]

		if command := model.key(next); command != nil {
			commands = append(commands, command)
		}
	}

	return commands
}

// control handles the keys that run, leave or search.
func (model *Model) control(name string) (tea.Cmd, bool) {
	switch name {
	case "enter":
		return model.submit(model.line.text()), true
	case keyInterrupt:
		return model.interrupt(), true
	case "ctrl+d":
		return model.endOfInput(), true
	case "ctrl+z":
		if model.engine.Mode() == shell.ModeExec {
			return nil, true
		}

		return model.submit("end"), true
	case "ctrl+l":
		return tea.ClearScreen, true
	case "ctrl+r":
		model.search = search{active: true, index: model.engine.History().Len(), saved: model.line.text()}
		return nil, true
	case "up", "ctrl+p":
		model.recall(-1)
		return nil, true
	case "down", "ctrl+n":
		model.recall(1)
		return nil, true
	}

	return nil, false
}

// edit handles the keys that move the cursor or delete text, and reports
// whether the key was one of them.
func (model *Model) edit(name string) bool {
	actions := map[string]func(){
		"left": model.line.left, "ctrl+b": model.line.left,
		"right": model.line.right, "ctrl+f": model.line.right,
		"home": model.line.home, "ctrl+a": model.line.home,
		"end": model.line.end, "ctrl+e": model.line.end,
		"alt+b": model.line.wordLeft, "alt+left": model.line.wordLeft, "ctrl+left": model.line.wordLeft,
		"alt+f": model.line.wordRight, "alt+right": model.line.wordRight, "ctrl+right": model.line.wordRight,
		"backspace": model.line.backspace, "ctrl+h": model.line.backspace,
		"delete": model.line.deleteForward,
		"ctrl+w": model.line.deleteWord, "alt+backspace": model.line.deleteWord,
		"ctrl+u": model.line.killToStart,
		"ctrl+k": model.line.killToEnd,
	}

	action, known := actions[name]
	if known {
		action()
	}

	return known
}

// typed inserts printable text. A question mark outside quotes asks for
// help instead, without waiting for enter.
func (model *Model) typed(message tea.KeyPressMsg) tea.Cmd {
	if message.Text == "" || message.Mod.Contains(tea.ModCtrl) || message.Mod.Contains(tea.ModAlt) {
		return nil
	}

	if message.Text == "?" && !model.engine.Pending() && !quoted(model.line.before()) {
		return model.help()
	}

	model.line.insert(message.Text)

	return nil
}

// quoted reports whether the end of text lies inside an open quote.
func quoted(text string) bool {
	var quote rune

	escaped := false

	for _, char := range text {
		switch {
		case escaped:
			escaped = false
		case quote == '"' && char == '\\':
			escaped = true
		case quote != 0 && char == quote:
			quote = 0
		case quote == 0 && (char == '"' || char == '\''):
			quote = char
		}
	}

	return quote != 0
}

// help prints what can follow the line up to the cursor and leaves the
// line as it is.
func (model *Model) help() tea.Cmd {
	blocks := model.engine.Help(model.line.before())
	rendered := NewRenderer(model.theme).Render(blocks, model.width)

	return tea.Sequence(
		model.print(model.echo(model.line.before()+"?")),
		model.print(rendered),
	)
}

// interrupt handles ctrl+c on the prompt: it drops the line, and on an
// empty line pressed twice it tells how to leave.
func (model *Model) interrupt() tea.Cmd {
	if model.engine.Pending() {
		return model.submit("no")
	}

	if !model.line.empty() {
		echo := model.print(model.echo(model.line.text() + "^C"))
		model.line.clear()
		model.interrupts = 0

		return echo
	}

	model.interrupts++
	if model.interrupts > 1 {
		model.hint = quitHint
	}

	return nil
}

// endOfInput handles ctrl+d: it leaves the shell on an empty line and
// deletes the character at the cursor otherwise.
func (model *Model) endOfInput() tea.Cmd {
	if !model.line.empty() {
		model.line.deleteForward()
		return nil
	}

	if model.engine.Pending() {
		return model.submit("no")
	}

	return model.submit("quit")
}

// recall moves through the history: -1 to the previous line, 1 to the
// next. The line being typed is kept and comes back at the end.
func (model *Model) recall(step int) {
	history := model.engine.History()
	target := model.historyAt + step

	if target < 0 || target > history.Len() {
		return
	}

	if model.historyAt == history.Len() {
		model.draft = model.line.text()
	}

	model.historyAt = target

	if entry, found := history.At(target); found {
		model.line.set(entry)
		return
	}

	model.line.set(model.draft)
}

// searchKey handles a key during the reverse history search.
func (model *Model) searchKey(name string, message tea.KeyPressMsg) tea.Cmd {
	switch name {
	case "ctrl+r":
		model.searchNext(model.search.index)
	case "backspace", "ctrl+h":
		if query := []rune(model.search.query); len(query) > 0 {
			model.search.query = string(query[:len(query)-1])
			model.searchNext(model.engine.History().Len())
		}
	case "esc", "ctrl+g", keyInterrupt:
		model.line.set(model.search.saved)
		model.search = search{}
	case "enter":
		model.search = search{}
		return model.submit(model.line.text())
	default:
		if message.Text != "" && !message.Mod.Contains(tea.ModCtrl) && !message.Mod.Contains(tea.ModAlt) {
			model.search.query += message.Text
			model.searchNext(model.engine.History().Len())

			return nil
		}

		// Any other key accepts the found line and acts on it.
		model.search = search{}

		return model.key(message)
	}

	return nil
}

// searchNext shows the newest history line before an index that contains
// the query.
func (model *Model) searchNext(before int) {
	history := model.engine.History()

	found := history.SearchBackward(model.search.query, before)
	if found < 0 {
		return
	}

	model.search.index = found

	if entry, exists := history.At(found); exists {
		model.line.set(entry)
	}
}

// complete handles tab: a single candidate is completed inline, several
// open the menu and further presses cycle through it.
func (model *Model) complete(backward bool) tea.Cmd {
	if len(model.menu.candidates) > 0 {
		model.cycle(backward)
		return nil
	}

	candidates, from := model.engine.Complete(model.line.text(), model.line.offset())

	switch len(candidates) {
	case 0:
		return nil
	case 1:
		model.line.replaceBefore(from, candidates[0].Text+" ")
		return nil
	}

	model.menu = menu{candidates: candidates, selected: -1, from: from}

	if prefix := commonPrefix(candidates); len(prefix) > model.line.offset()-from {
		model.line.replaceBefore(from, prefix)
	}

	return nil
}

// cycle selects the next or the previous candidate of the menu and puts it
// on the line.
func (model *Model) cycle(backward bool) {
	count := len(model.menu.candidates)

	switch {
	case backward && model.menu.selected <= 0:
		model.menu.selected = count - 1
	case backward:
		model.menu.selected--
	default:
		model.menu.selected = (model.menu.selected + 1) % count
	}

	model.line.replaceBefore(model.menu.from, model.menu.candidates[model.menu.selected].Text)
}

// commonPrefix returns the longest text every candidate starts with,
// ignoring case; it is taken from the first candidate.
func commonPrefix(candidates []shell.Candidate) string {
	prefix := []rune(candidates[0].Text)

	for _, candidate := range candidates[1:] {
		other := []rune(candidate.Text)
		length := 0

		for length < len(prefix) && length < len(other) && strings.EqualFold(string(prefix[length]), string(other[length])) {
			length++
		}

		prefix = prefix[:length]
	}

	return string(prefix)
}
