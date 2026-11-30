package shell

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// maxScriptLine is the longest line a script may hold, in bytes.
const maxScriptLine = 1 << 20

// ScriptOptions tunes how a script runs.
type ScriptOptions struct {
	// AssumeYes answers every confirmation with yes. Without it a command
	// that asks for confirmation fails, so scripts never act by accident.
	AssumeYes bool

	// Source names where the lines come from in error messages, such as
	// "stdin" or "-c".
	Source string
}

// helpSign asks for context help when it ends a line outside quotes.
const helpSign = "?"

// scriptRun is the state of one run of a script.
type scriptRun struct {
	writer  io.Writer
	options ScriptOptions

	// changed reports whether a line changed something on the controller.
	changed bool
}

// RunScript runs lines from a reader one after the other, the way a
// configuration is pasted into a network device, and writes each command's
// output to the writer. Guidance meant for a person at the prompt is left
// out. A line that ends in "?" prints what can follow instead of running.
// The script stops at the first failing line; the returned error has a
// ScriptError with the line number as its cause. At the end of the script
// the shell returns to exec mode, which applies staged changes.
func (shell *Shell) RunScript(ctx context.Context, reader io.Reader, writer io.Writer, options ScriptOptions) humane.Error {
	if shell.options.renderer == nil {
		return noRenderer()
	}

	shell.script = true
	defer func() { shell.script = false }()

	run := &scriptRun{writer: writer, options: options}

	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, bufio.MaxScanTokenSize), maxScriptLine)

	number := 0

	for scanner.Scan() {
		number++

		quit, lineErr := shell.runLine(ctx, run, scanner.Text(), number)
		if lineErr != nil || quit {
			return lineErr
		}
	}

	if scanErr := scanner.Err(); scanErr != nil {
		return humane.Wrap(scanErr, fmt.Sprintf("The commands from %s could not be read.", options.Source),
			"Check that the input is text with one command per line.")
	}

	if shell.Mode() == ModeExec {
		return nil
	}

	// The script ended inside a mode: return to exec mode. Staged changes
	// nobody committed make that fail.
	if result := shell.Execute(ctx, "end"); result.Err != nil {
		return run.failure(number, "", result.Err)
	}

	return nil
}

// helpPrefix returns the text before a question mark that ends the line
// outside quotes, and whether the line asks for help that way.
func helpPrefix(line string) (string, bool) {
	trimmed := strings.TrimRight(line, " \t")
	if !strings.HasSuffix(trimmed, helpSign) {
		return "", false
	}

	segments := tokenize(trimmed)
	last := segments[len(segments)-1].tokens

	if len(last) == 0 || last[len(last)-1].quoted {
		return "", false
	}

	return strings.TrimSuffix(trimmed, helpSign), true
}

// scriptHelp prints what can follow a prefix, like the "?" key does at the
// prompt. A prefix that cannot be parsed fails like the line itself would.
func (shell *Shell) scriptHelp(ctx context.Context, run *scriptRun, prefix string) humane.Error {
	if shell.Stale() {
		// Help lists known names; without them it still lists the words.
		_ = shell.Refresh(ctx)
	}

	blocks := shell.Help(prefix)

	for _, block := range blocks {
		if marker, isMarker := block.(Marker); isMarker {
			return humane.New(fmt.Sprintf("Nothing can follow %q: the text before the question mark is not understood.", strings.TrimSpace(prefix)),
				marker.Hints...)
		}
	}

	return writeOutput(run.writer, shell.options.renderer.Render(blocks, shell.options.width))
}

// runLine runs one line of a script and reports whether the shell quit.
func (shell *Shell) runLine(ctx context.Context, run *scriptRun, line string, number int) (bool, humane.Error) {
	if prefix, asksHelp := helpPrefix(line); asksHelp && !shell.Pending() {
		if helpErr := shell.scriptHelp(ctx, run, prefix); helpErr != nil {
			return false, run.failure(number, line, helpErr)
		}

		return false, nil
	}

	result := shell.Execute(ctx, line)
	run.changed = run.changed || result.Changed

	if result.Confirm != "" && result.Err == nil {
		if !run.options.AssumeYes {
			// The pending confirmation is answered with no, so the shell is
			// left in a clean state.
			shell.Execute(ctx, "no")

			return false, run.failure(number, line, humane.New(
				fmt.Sprintf("The command needs confirmation (%s), and a script cannot answer.", result.Confirm),
				"Pass `--yes` to confirm every question of the script."))
		}

		if writeErr := writeOutput(run.writer, result.Output); writeErr != nil {
			return false, writeErr
		}

		result = shell.Execute(ctx, "yes")
		run.changed = run.changed || result.Changed
	}

	if writeErr := writeOutput(run.writer, result.Output); writeErr != nil {
		return false, writeErr
	}

	if result.Err != nil {
		return false, run.failure(number, line, result.Err)
	}

	return result.Quit, nil
}

// writeOutput writes a command's output followed by a newline.
func writeOutput(writer io.Writer, output string) humane.Error {
	if output == "" {
		return nil
	}

	if _, writeErr := fmt.Fprintln(writer, output); writeErr != nil {
		return humane.Wrap(writeErr, "The output could not be written.",
			"Check that the terminal or the pipe the shell writes to is still open.")
	}

	return nil
}

// failure wraps the error of a line with its position in the script and
// says whether the script changed anything before it stopped.
func (run *scriptRun) failure(number int, line string, cause humane.Error) humane.Error {
	advice := append([]string{}, cause.Advice()...)

	// The line is quoted the way the history keeps it: without a secret.
	if line != "" {
		line = historyLine(line, tokenize(line)[0].tokens)
	}

	if run.changed {
		advice = append(advice, "The script stopped at this line; the changes made before it were applied.")
	} else {
		advice = append(advice, "The script stopped at this line. Nothing was changed.")
	}

	// The message says where the script failed; why is the cause's own
	// message, which is shown with it and must not be said twice.
	message := fmt.Sprintf("Line %d of %s failed (`%s`).", number, run.options.Source, line)
	if line == "" {
		// Not a line of the script: what it left behind when it ended.
		message = fmt.Sprintf("%s ended after line %d in an unfinished state.", format.Sentence(run.options.Source), number)
	}

	return humane.Wrap(ScriptError{Number: number, Line: line, Cause: cause}, message, advice...)
}
