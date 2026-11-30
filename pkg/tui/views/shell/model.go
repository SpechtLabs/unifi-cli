package shell

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/shell"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// spinnerInterval is the time between two frames of the spinner.
const spinnerInterval = 80 * time.Millisecond

// quitHint is shown when ctrl+c is pressed twice on an empty line.
const quitHint = "Press ctrl+d or type `exit` to leave the shell."

// executedMsg carries the result of a command back to the model.
type executedMsg struct {
	result shell.Result
}

// refreshedMsg reports that the names behind completion were reloaded.
type refreshedMsg struct {
	err error
}

// printedMsg reports that a block was printed above the prompt.
type printedMsg struct{}

// repaint is appended to the view a varying number of times. It draws
// nothing, but makes the view differ from the last one, see Model.print.
const repaint = "\x1b[m"

// repaintStates is the number of different suffixes the view cycles
// through. Two views only look alike to the renderer after this many
// prints without a frame in between, which does not happen: every print
// draws a frame first.
const repaintStates = 8

// tickMsg advances the spinner.
type tickMsg struct{}

// menu is the completion menu below the prompt.
type menu struct {
	candidates []shell.Candidate
	selected   int
	from       int
}

// search is the state of the reverse history search.
type search struct {
	active bool
	query  string
	index  int
	saved  string
}

// Model is the interactive front end of the shell: an inline bubbletea
// program that prints output above the prompt, so it stays in the
// terminal's scrollback like in any shell.
type Model struct {
	engine  *shell.Shell
	theme   theme.Theme
	options options

	line   editor
	prompt shell.Prompt
	width  int

	running    bool
	cancel     context.CancelFunc
	frame      int
	refreshing bool
	queue      []string
	ahead      []tea.KeyPressMsg

	menu       menu
	search     search
	historyAt  int
	draft      string
	interrupts int
	hint       string
	quitting   bool

	// prints counts the blocks printed above the prompt.
	prints int
}

var _ tea.Model = (*Model)(nil)

// NewModel returns the front end of a shell engine, styled by a theme.
func NewModel(engine *shell.Shell, shellTheme theme.Theme, optionFunctions ...Option) *Model {
	if engine == nil {
		// Without an engine there is nothing to drive: the program quits
		// as soon as it starts.
		return &Model{theme: shellTheme, options: resolveOptions(optionFunctions), quitting: true}
	}

	return &Model{
		engine:    engine,
		theme:     shellTheme,
		options:   resolveOptions(optionFunctions),
		prompt:    engine.Prompt(),
		historyAt: engine.History().Len(),
	}
}

// Init implements tea.Model: it prints the banner and loads the names
// behind completion in the background.
func (model *Model) Init() tea.Cmd {
	if model.engine == nil {
		return tea.Quit
	}

	commands := []tea.Cmd{model.refresh()}

	if model.options.banner != "" {
		commands = append(commands, model.print(model.options.banner+"\n"))
	}

	return tea.Batch(commands...)
}

// Update implements tea.Model.
func (model *Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	if model.engine == nil {
		return model, tea.Quit
	}

	switch typed := message.(type) {
	case tea.WindowSizeMsg:
		model.width = typed.Width

		if !model.running {
			model.engine.SetWidth(model.width)
		}
	case tea.KeyPressMsg:
		return model, model.key(typed)
	case tea.PasteMsg:
		return model, model.paste(typed.Content)
	case executedMsg:
		return model, model.executed(typed.result)
	case printedMsg:
		model.prints++
	case refreshedMsg:
		model.refreshing = false

		if typed.err != nil {
			model.options.report(typed.err)
		}
	case tickMsg:
		if model.running {
			model.frame++
			return model, model.tick()
		}
	}

	return model, nil
}

// View implements tea.Model: the prompt with the line, or the spinner while
// a command runs, and below it the completion menu or a hint.
func (model *Model) View() tea.View {
	if model.quitting {
		return tea.NewView("")
	}

	if model.running {
		return tea.NewView(model.spinner())
	}

	head, cursor := model.promptLine()
	lines := []string{head}

	if rendered := Menu(model.theme, model.menu.candidates, model.menu.selected, model.width); rendered != "" {
		lines = append(lines, rendered)
	}

	if model.hint != "" {
		lines = append(lines, model.theme.Style(theme.ToneMuted).Render(model.hint))
	}

	view := tea.NewView(strings.Join(lines, "\n") + strings.Repeat(repaint, model.prints%repaintStates))
	view.Cursor = cursor

	return view
}

// print prints a block above the prompt and then makes the view repaint.
// Printing above an inline program leaves the terminal's cursor in the
// first column of the view, and the renderer only moves it back when it
// draws a view that differs from the last one. After a print the prompt is
// usually the same as before, so the cursor would sit on the first letter
// of the prompt. The message that follows the print changes an invisible
// suffix of the view, which makes the renderer place the cursor again.
func (model *Model) print(text string) tea.Cmd {
	return tea.Sequence(model.options.print(text), func() tea.Msg { return printedMsg{} })
}

// promptLine returns the prompt with the edited line, wrapped at the
// terminal's width, and where the terminal's cursor belongs in it.
func (model *Model) promptLine() (string, *tea.Cursor) {
	lead := Prompt(model.theme, model.prompt)
	if model.search.active {
		lead = model.theme.Style(theme.ToneMuted).Render("(reverse-i-search)`" + model.search.query + "': ")
	}

	head := model.wrap(lead + model.line.text())

	// Wrapping is greedy, so the text left of the cursor wraps the same way
	// on its own as it does inside the whole line: its last row is the
	// cursor's row, and the width of that row is the cursor's column.
	rows := strings.Split(model.wrap(lead+model.line.before()), "\n")
	row := len(rows) - 1
	column := ansi.StringWidth(rows[row])

	if model.width > 0 && column >= model.width {
		// The text ends exactly at the right edge: the cursor belongs at
		// the start of the next row, which the view must then have.
		column, row = 0, row+1

		if strings.Count(head, "\n") < row {
			head += "\n"
		}
	}

	return head, tea.NewCursor(column, row)
}

// wrap breaks a line at the terminal's width.
func (model *Model) wrap(line string) string {
	if model.width <= 0 {
		return line
	}

	return ansi.Hardwrap(line, model.width, true)
}

// spinner renders the line shown while a command runs.
func (model *Model) spinner() string {
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	if model.theme.Glyphs.Set == theme.GlyphsASCII {
		frames = []string{"|", "/", "-", `\`}
	}

	return model.theme.Style(theme.TonePrimary).Render(frames[model.frame%len(frames)]) + " " +
		model.theme.Style(theme.ToneMuted).Render("working, ctrl+c cancels")
}

// tick schedules the next frame of the spinner.
func (model *Model) tick() tea.Cmd {
	return tea.Tick(spinnerInterval, func(time.Time) tea.Msg { return tickMsg{} })
}

// refresh reloads the names behind completion in the background.
func (model *Model) refresh() tea.Cmd {
	if model.refreshing {
		return nil
	}

	model.refreshing = true

	engine := model.engine
	ctx, cancel := model.options.newContext()

	return func() tea.Msg {
		defer cancel()

		if refreshErr := engine.Refresh(ctx); refreshErr != nil {
			return refreshedMsg{err: refreshErr}
		}

		return refreshedMsg{}
	}
}

// echo returns the prompt with a line as it is left in the scrollback.
func (model *Model) echo(line string) string {
	return Prompt(model.theme, model.prompt) + line
}

// submit prints the line into the scrollback and runs it.
func (model *Model) submit(line string) tea.Cmd {
	echo := model.print(model.echo(line))

	model.line.clear()
	model.closeMenu()
	model.search = search{}
	model.hint = ""
	model.interrupts = 0

	if strings.TrimSpace(line) == "" && !model.engine.Pending() {
		return echo
	}

	model.running = true
	model.frame = 0

	engine := model.engine
	ctx, cancel := model.options.newContext()
	model.cancel = cancel

	run := func() tea.Msg {
		return executedMsg{result: engine.Execute(ctx, line)}
	}

	return tea.Batch(tea.Sequence(echo, run), model.tick())
}

// executed prints what a command produced and gets ready for the next line.
func (model *Model) executed(result shell.Result) tea.Cmd {
	model.running = false

	if model.cancel != nil {
		model.cancel()
		model.cancel = nil
	}

	model.engine.SetWidth(model.width)
	model.prompt = model.engine.Prompt()
	model.historyAt = model.engine.History().Len()
	model.draft = ""

	commands := []tea.Cmd{}

	if result.Output != "" {
		commands = append(commands, model.print(result.Output))
	}

	if result.Problem != "" {
		commands = append(commands, model.print(result.Problem))
	}

	if saveErr := model.engine.History().Save(); saveErr != nil {
		model.options.report(saveErr)
	}

	if result.Clear {
		commands = append(commands, tea.ClearScreen)
	}

	if result.Quit {
		model.quitting = true
		return tea.Sequence(append(commands, tea.Quit)...)
	}

	if result.Err != nil {
		model.queue = nil
	}

	if len(model.queue) > 0 {
		next := model.queue[0]
		model.queue = model.queue[1:]

		return tea.Sequence(append(commands, model.submit(next))...)
	}

	if result.Changed || model.engine.Stale() {
		commands = append(commands, model.refresh())
	}

	return tea.Sequence(append(commands, model.replay()...)...)
}

// paste inserts pasted text. Several lines are run one after the other,
// the way a configuration is pasted into a network device; the last line
// stays on the prompt unless the paste ended with a line break.
func (model *Model) paste(content string) tea.Cmd {
	if model.running {
		return nil
	}

	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	if len(lines) == 1 {
		model.line.insert(content)
		model.closeMenu()

		return nil
	}

	first := model.line.before() + lines[0]
	rest := lines[1 : len(lines)-1]
	tail := lines[len(lines)-1]

	model.queue = append(model.queue, rest...)
	if strings.TrimSpace(tail) != "" {
		model.queue = append(model.queue, tail)
	}

	return model.submit(first)
}

// closeMenu hides the completion menu.
func (model *Model) closeMenu() {
	model.menu = menu{selected: -1}
}
