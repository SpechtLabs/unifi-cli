package support

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/internal/app"
)

// The environment variables naming the user's editor, most specific first.
const (
	envVisual = "VISUAL"
	envEditor = "EDITOR"
)

// The editors used when neither variable is set.
const (
	fallbackEditor        = "vi"
	fallbackEditorWindows = "notepad"
)

// privateFile is the mode of files that may hold secrets or name accounts.
const privateFile = 0o600

// Editor opens the file at path for the user to edit and returns when they
// are done. cmd supplies the context and the streams the editor is attached
// to. Tests replace it with a function that rewrites the file.
type Editor func(cmd *cobra.Command, path string) humane.Error

// EnvironmentEditor returns the Editor every command uses: the program
// named by $VISUAL, then $EDITOR, then vi (notepad on Windows), attached to
// the command's streams. The variable is read like a shell would read it,
// so `code --wait` and a quoted path with spaces both work.
func EnvironmentEditor(application *app.App) Editor {
	return func(cmd *cobra.Command, path string) humane.Error {
		line := EditorCommandLine(application)

		words, splitErr := SplitCommandLine(line)
		if splitErr != nil || len(words) == 0 {
			return humane.New(fmt.Sprintf("The editor setting `%s` cannot be read as a command.", line),
				"Set EDITOR to a program and its arguments, for example `EDITOR=\"code --wait\"`.",
				"Quote a path that holds spaces: `EDITOR='\"/Applications/My Editor/bin/edit\" --wait'`.")
		}

		process := exec.CommandContext(cmd.Context(), words[0], append(words[1:], path)...) //nolint:gosec // G204: running the user's own $EDITOR is the purpose
		process.Stdin = cmd.InOrStdin()
		process.Stdout = cmd.OutOrStdout()
		process.Stderr = cmd.ErrOrStderr()

		if runErr := process.Run(); runErr != nil {
			return humane.Wrap(runErr, fmt.Sprintf("The editor `%s` did not finish successfully.", line),
				"Check that the editor is installed and on your PATH.",
				"Set the editor to use with the EDITOR environment variable, for example `EDITOR=nano`.",
				"For editors that return at once, pass their wait flag, for example `EDITOR=\"code --wait\"`.")
		}

		return nil
	}
}

// EditorCommandLine returns the user's editor setting: $VISUAL, then
// $EDITOR, then the platform's fallback.
func EditorCommandLine(application *app.App) string {
	for _, variable := range []string{envVisual, envEditor} {
		if value, set := application.LookupEnv(variable); set && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}

	if runtime.GOOS == "windows" {
		return fallbackEditorWindows
	}

	return fallbackEditor
}

// SplitCommandLine splits a command line into words the way a POSIX shell
// does, without any expansion: words are separated by blanks, single quotes
// keep everything literal, double quotes keep blanks and let a backslash
// escape a quote or a backslash, and a backslash outside quotes escapes the
// next character. An unterminated quote is an error.
func SplitCommandLine(line string) ([]string, humane.Error) {
	splitter := &wordSplitter{}

	for _, char := range line {
		splitter.read(char)
	}

	if splitter.quote != 0 || splitter.escaped {
		return nil, humane.New(fmt.Sprintf("The command line `%s` ends inside a quote or after a backslash.", line),
			"Close the quote, or remove the trailing backslash.")
	}

	splitter.endWord()

	return splitter.words, nil
}

// wordSplitter is the state of splitting one command line.
type wordSplitter struct {
	words   []string
	word    strings.Builder
	started bool
	quote   rune
	escaped bool
}

// read consumes one character.
func (splitter *wordSplitter) read(char rune) {
	switch {
	case splitter.escaped:
		splitter.word.WriteRune(char)
		splitter.escaped = false
	case char == '\\' && splitter.quote != '\'':
		splitter.escaped, splitter.started = true, true
	case splitter.quote != 0:
		splitter.readQuoted(char)
	case char == '\'' || char == '"':
		splitter.quote, splitter.started = char, true
	case char == ' ' || char == '\t':
		splitter.endWord()
	default:
		splitter.word.WriteRune(char)
		splitter.started = true
	}
}

// readQuoted consumes one character inside quotes.
func (splitter *wordSplitter) readQuoted(char rune) {
	if char == splitter.quote {
		splitter.quote = 0
		return
	}

	splitter.word.WriteRune(char)
}

// endWord finishes the word being read, if any.
func (splitter *wordSplitter) endWord() {
	if !splitter.started {
		return
	}

	splitter.words = append(splitter.words, splitter.word.String())
	splitter.word.Reset()
	splitter.started = false
}

// ReplaceFile writes data to path so that the file is either the old one or
// the complete new one, never something in between: the data goes to a
// temporary file in the same directory, readable only by the user, which is
// then renamed over the target. The directory is created when missing.
func ReplaceFile(path string, data []byte) humane.Error {
	directory := filepath.Dir(path)

	if mkdirErr := os.MkdirAll(directory, 0o700); mkdirErr != nil {
		return humane.Wrap(mkdirErr, fmt.Sprintf("The directory %q could not be created.", directory),
			"Check the permissions of the parent directory.")
	}

	temporary, createErr := os.CreateTemp(directory, ".unifi-*")
	if createErr != nil {
		return humane.Wrap(createErr, fmt.Sprintf("The file %q could not be written.", path),
			"Check the permissions of its directory.")
	}

	_, writeErr := temporary.Write(data)
	chmodErr := temporary.Chmod(privateFile)
	closeErr := temporary.Close()

	if failure := errors.Join(writeErr, chmodErr, closeErr); failure != nil {
		_ = os.Remove(temporary.Name())

		return humane.Wrap(failure, fmt.Sprintf("The file %q could not be written.", path),
			"Check the free disk space.")
	}

	if renameErr := os.Rename(temporary.Name(), path); renameErr != nil {
		_ = os.Remove(temporary.Name())

		return humane.Wrap(renameErr, fmt.Sprintf("The file %q could not be replaced.", path),
			"Check the file's permissions.")
	}

	return nil
}
