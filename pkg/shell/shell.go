package shell

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// commandTimeout bounds one command.
const commandTimeout = 2 * time.Minute

// commentSigns start a line the shell ignores, as in a saved configuration.
const commentSigns = "!#"

// Result is what running one line produced.
type Result struct {
	// Output is the rendered output of the command, after its filters. It
	// carries no trailing newline and is empty when there is nothing to
	// print.
	Output string

	// Problem is the rendered error, empty when the command succeeded: a
	// caret marker for a line that could not be parsed, else the error with
	// its advice.
	Problem string

	// Blocks is the output before rendering and filtering.
	Blocks []Block

	// Data is the structured form of the output, when the command has one.
	Data any

	// Confirm is the question of a confirmation the command asks for. The
	// next line passed to Execute is the answer: an empty line, "y" or
	// "yes" proceeds, anything else cancels.
	Confirm string

	// Changed reports whether the command changed something on the
	// controller.
	Changed bool

	// Quit reports whether the shell should close.
	Quit bool

	// Clear reports whether the front end should clear the screen.
	Clear bool

	// Err is the error of the command, nil when it succeeded.
	Err humane.Error
}

// outcome is what a handler returns.
type outcome struct {
	blocks  []Block
	data    any
	err     humane.Error
	quit    bool
	clear   bool
	changed bool
	confirm *confirmation

	// records are the objects behind the rows of the first table of the
	// output, one per row. Text filters in front of `| json` select among
	// them.
	records []any

	// touched names the parts of the name cache a change made outdated.
	touched []cacheKey
}

// confirmation is an action waiting for the user's consent.
type confirmation struct {
	question string
	run      func(ctx context.Context) outcome
}

// confirmed runs an action that may disrupt something. Like the command
// line, the shell only asks when there is something to disrupt: a port with
// link or power, a device or a client that is online. Otherwise the action
// runs at once.
func (shell *Shell) confirmed(ctx context.Context, disrupts bool, question string, run func(ctx context.Context) outcome) outcome {
	if !disrupts {
		return run(ctx)
	}

	return outcome{confirm: &confirmation{question: question, run: run}}
}

// failed returns an outcome that carries an error.
func failed(err humane.Error) outcome {
	return outcome{err: err}
}

// then appends another outcome: blocks add up, the rest is taken from next.
func (first outcome) then(next outcome) outcome {
	next.blocks = append(append([]Block{}, first.blocks...), next.blocks...)
	next.changed = next.changed || first.changed
	next.touched = append(append([]cacheKey{}, first.touched...), next.touched...)

	if next.data == nil {
		next.data = first.data
	}

	return next
}

// Shell is the engine of the interactive shell: it holds the mode stack and
// runs lines. A Shell is not safe for concurrent use, with one exception:
// Refresh and Stale may be called while a command runs.
type Shell struct {
	backend Backend
	options options
	grammar *grammar
	cache   *cache
	stack   []mode
	pending *confirmation

	// line counts the lines Execute ran. Data loaded for the current line
	// is reused within it.
	line int

	// script is set while RunScript runs: guidance for a person at the
	// prompt is then left out of the output.
	script bool
}

// New returns a shell in exec mode on a backend.
func New(backend Backend, optionFunctions ...Option) *Shell {
	return &Shell{
		backend: backend,
		options: resolveOptions(optionFunctions),
		grammar: newGrammar(),
		cache:   newCache(),
		stack:   []mode{{kind: ModeExec}},
	}
}

// SetWidth sets the width output is rendered at. Zero means unlimited.
func (shell *Shell) SetWidth(width int) {
	shell.options.width = width
}

// History returns the command history of the shell.
func (shell *Shell) History() *History {
	return shell.options.history
}

// Mode returns the kind of the current mode.
func (shell *Shell) Mode() ModeKind {
	return shell.top().kind
}

// Pending reports whether the shell waits for the answer to a confirmation.
func (shell *Shell) Pending() bool {
	return shell.pending != nil
}

// Prompt returns the prompt of the current mode.
func (shell *Shell) Prompt() Prompt {
	if shell.pending != nil {
		return Prompt{Confirm: shell.pending.question}
	}

	top := shell.top()

	return Prompt{
		Context:    shell.backend.ContextName(),
		Site:       shell.backend.Site().Name,
		Mode:       top.label(),
		Privileged: top.kind != ModeExec,
	}
}

// top returns the current mode.
func (shell *Shell) top() mode {
	return shell.stack[len(shell.stack)-1]
}

// push enters a mode.
func (shell *Shell) push(next mode) {
	shell.stack = append(shell.stack, next)
}

// Execute runs one line in the current mode and returns what it produced.
// Empty lines and lines starting with "!" or "#" do nothing. While a
// confirmation is pending, the line is the answer to it.
func (shell *Shell) Execute(ctx context.Context, line string) Result {
	if shell.options.renderer == nil {
		return Result{Err: noRenderer()}
	}

	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()

	shell.line++

	indent := format.Width(shell.Prompt().String())

	if shell.pending != nil {
		return shell.finish(shell.answer(ctx, line), nil, indent)
	}

	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.ContainsRune(commentSigns, rune(trimmed[0])) {
		return Result{}
	}

	segments := tokenize(line)
	shell.options.history.Add(historyLine(line, segments[0].tokens))
	if unterminated := openQuote(line, segments); unterminated != nil {
		return shell.finish(failed(unterminated), nil, indent)
	}

	if redirectErr := redirection(segments); redirectErr != nil {
		return shell.finish(failed(redirectErr), nil, indent)
	}

	filters, pipeErr := parsePipes(line, segments[1:])
	if pipeErr != nil {
		return shell.finish(failed(pipeErr), nil, indent)
	}

	result := shell.dispatch(ctx, line, segments[0].tokens)
	if result.err != nil && ctx.Err() != nil {
		result.err = canceled(ctx)
	}

	return shell.finish(result, filters, indent)
}

// noRenderer is the error of a shell that was built without a renderer.
func noRenderer() humane.Error {
	return humane.New("The shell has no renderer, so it cannot print anything.",
		"Build it with `shell.WithRenderer`: the themed renderer of pkg/tui/views/shell, or `plain.Renderer{}` from pkg/shell/plain.")
}

// stagingWord is the keyword that stages a field. A value typed after it
// may be a secret.
const stagingWord = "set"

// historyLine returns a line the way the history remembers it. A secret
// typed in `set <path> <value>` is replaced by the redaction marker, in
// every mode and for every abbreviation of the keyword, so that no
// passphrase reaches the history file or `show history`.
func historyLine(line string, tokens []token) string {
	const valueIndex = 2

	if len(tokens) <= valueIndex || tokens[0].quoted {
		return strings.TrimSpace(line)
	}

	if !strings.HasPrefix(stagingWord, strings.ToLower(tokens[0].text)) || !secretPath(tokens[1].text) {
		return strings.TrimSpace(line)
	}

	return strings.TrimSpace(line[:tokens[valueIndex].start]) + " " + manifest.Redacted
}

// canceled explains why a command stopped early.
func canceled(ctx context.Context) humane.Error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return humane.New("The command took too long and was stopped.",
			"Check that the controller is reachable and try again.")
	}

	return humane.New("The command was interrupted.", "Run it again to retry.")
}

// redirectSign starts a shell redirection, which this shell does not have.
const redirectSign = ">"

// redirection returns an error when a line tries to redirect its output
// the way a system shell does: an unquoted word that starts with ">".
func redirection(segments []segment) humane.Error {
	for _, current := range segments {
		for _, word := range current.tokens {
			if word.quoted || !strings.HasPrefix(word.text, redirectSign) {
				continue
			}

			return humane.New("The shell has no output redirection: `>` and `>>` are not understood here.",
				"Redirect the whole command from your system shell: `unifi shell -c \"show clients\" > clients.txt`.",
				"For data another program reads, end the command with `| json`.",
				"To search for text that starts with `>`, put it in quotes.")
		}
	}

	return nil
}

// openQuote returns an error when the line ends inside quotes.
func openQuote(line string, segments []segment) humane.Error {
	last := segments[len(segments)-1].tokens
	if len(last) == 0 || !last[len(last)-1].open {
		return nil
	}

	return SyntaxError{
		Kind: SyntaxInvalid, Line: line, Position: last[len(last)-1].start, Word: last[len(last)-1].text,
		Suggestion: quoteWord(last[len(last)-1].text),
	}.humane()
}

// dispatch parses the command words in the current mode and runs the
// command. A configuration sub-mode also accepts the commands of
// configuration mode: the shell leaves the sub-mode first, as a network
// operating system does.
func (shell *Shell) dispatch(ctx context.Context, line string, tokens []token) outcome {
	names := shell.loadingNames(ctx)

	result := walk(shell.grammar.levelFor(shell.top()), line, tokens, names)
	leave := false

	if result.fault != nil && result.consumed == 0 && len(shell.stack) > configDepth {
		if fallback := walk(shell.grammar.config, line, tokens, names); fallback.consumed > 0 {
			result, leave = fallback, true
		}
	}

	if result.fault != nil {
		return failed(result.fault.humane())
	}

	if !result.runnable() {
		return failed(incomplete(result.level, line).humane())
	}

	left := outcome{}

	if leave {
		left = shell.leaveTo(configDepth)
		if left.err != nil {
			return left
		}
	}

	return left.then(result.last().execute(ctx, shell, result.args))
}

// answer resolves a pending confirmation with the user's answer.
func (shell *Shell) answer(ctx context.Context, line string) outcome {
	pending := shell.pending
	shell.pending = nil

	switch strings.ToLower(strings.TrimSpace(line)) {
	case "", "y", "yes":
		return pending.run(ctx)
	}

	return outcome{blocks: []Block{info("Canceled, nothing was changed.")}}
}

// finish turns a handler's outcome into a Result: it renders the blocks,
// applies the filters and renders the error.
func (shell *Shell) finish(result outcome, filters []filter, indent int) Result {
	finished := Result{
		Blocks:  result.blocks,
		Data:    result.data,
		Changed: result.changed,
		Quit:    result.quit,
		Clear:   result.clear,
		Err:     result.err,
	}

	shell.cache.invalidate(result.touched...)

	if result.confirm != nil {
		shell.pending = result.confirm
		finished.Confirm = result.confirm.question
	}

	if printed := shell.printable(result.blocks); len(printed) > 0 {
		finished.Output = shell.options.renderer.Render(printed, shell.options.width)
	}

	if result.err == nil {
		filtered, filterErr := applyFilters(piped{
			rendered: finished.Output, data: result.data, records: result.records, rows: recordRows(result.blocks),
		}, filters)
		finished.Output, finished.Err = filtered, filterErr
	}

	if finished.Err != nil {
		finished.Problem = shell.options.renderer.Render(problemBlocks(finished.Err, indent), shell.options.width)
	}

	return finished
}

// printable returns the blocks to render: all of them at the prompt, and
// in a script all but the guidance for a person.
func (shell *Shell) printable(blocks []Block) []Block {
	if !shell.script {
		return blocks
	}

	printed := make([]Block, 0, len(blocks))

	for _, block := range blocks {
		if notice, isNotice := block.(Notice); isNotice && notice.Guidance {
			continue
		}

		printed = append(printed, block)
	}

	return printed
}

// problemBlocks describes an error as blocks: a caret marker for a syntax
// error, a notice with the advice for everything else.
func problemBlocks(err humane.Error, indent int) []Block {
	if syntaxError, isSyntax := AsSyntaxError(err); isSyntax {
		return []Block{Marker{
			Indent:   indent,
			Position: format.Width(syntaxError.Line[:min(syntaxError.Position, len(syntaxError.Line))]),
			Message:  syntaxError.Error(),
			Hints:    syntaxError.Advice(),
		}}
	}

	message, hints := explain(err)

	return []Block{Notice{Kind: NoticeError, Message: message, Hints: hints}}
}

// outsideAdvice marks advice of lower layers that names commands of the
// `unifi` command line, which do not exist inside the shell.
const outsideAdvice = "`unifi "

// explain flattens an error into its message and the advice of the whole
// chain, ending with the root cause. Advice from lower layers that points
// at `unifi` commands is left out: inside the shell the top layer already
// names the shell's own command.
func explain(err humane.Error) (string, []string) {
	hints := append([]string{}, err.Advice()...)
	root := ""

	for cause := err.Cause(); cause != nil; cause = errors.Unwrap(cause) {
		root = cause.Error()

		var nested humane.Error
		if !errors.As(cause, &nested) {
			continue
		}

		for _, advice := range nested.Advice() {
			if !slices.Contains(hints, advice) && !strings.Contains(advice, outsideAdvice) {
				hints = append(hints, advice)
			}
		}
	}

	if root != "" && root != err.Error() {
		hints = append(hints, "Cause: "+root)
	}

	return err.Error(), hints
}
