package shell

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// historyLimit is the number of lines a history keeps.
const historyLimit = 1000

// The permissions of the history file and its directory: commands can name
// devices and clients, so only the user may read them.
const (
	historyFileMode      fs.FileMode = 0o600
	historyDirectoryMode fs.FileMode = 0o700
)

// HistoryOption configures a History.
type HistoryOption func(*History)

// WithHistoryFile persists the history to a file.
func WithHistoryFile(path string) HistoryOption {
	return func(history *History) { history.path = path }
}

// History is the list of lines entered in the shell, oldest first. It drops
// immediate repetitions, moves a repeated older line to the end, and keeps
// the newest thousand lines.
//
// Several shells can share one history file: Save merges the lines of this
// session into what the file holds at that moment instead of overwriting
// it, so no shell loses the lines of another.
type History struct {
	path    string
	entries []string

	// unsaved holds the lines added since the last Save, in order.
	unsaved []string
}

// NewHistory returns an empty history. Without WithHistoryFile it lives in
// memory only.
func NewHistory(optionFunctions ...HistoryOption) *History {
	history := &History{}

	for _, option := range optionFunctions {
		if option != nil {
			option(history)
		}
	}

	return history
}

// Load reads the history file. A missing file is an empty history.
func (history *History) Load() humane.Error {
	if history.path == "" {
		return nil
	}

	stored, readErr := readHistory(history.path)
	if readErr != nil {
		return readErr
	}

	history.entries = stored

	for _, line := range history.unsaved {
		history.entries = appendLine(history.entries, line)
	}

	return nil
}

// readHistory reads the lines of a history file, oldest first. A missing
// file has no lines.
func readHistory(path string) ([]string, humane.Error) {
	file, openErr := os.Open(path) //nolint:gosec // G304: the history path comes from the application's own paths
	if errors.Is(openErr, fs.ErrNotExist) {
		return nil, nil
	}

	if openErr != nil {
		return nil, humane.Wrap(openErr, fmt.Sprintf("The shell history %q could not be read.", path),
			"Check the permissions of the file.",
			"The shell works without it; the history of this session is kept in memory.")
	}

	defer func() { _ = file.Close() }()

	lines := []string{}

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = appendLine(lines, scanner.Text())
	}

	if scanErr := scanner.Err(); scanErr != nil {
		return nil, humane.Wrap(scanErr, fmt.Sprintf("The shell history %q could not be read completely.", path),
			"Delete the file to start with an empty history.")
	}

	return lines, nil
}

// Save writes the history file. It reads what the file holds now, adds the
// lines of this session that were not saved yet, and replaces the file
// atomically through a temporary file with a unique name. Lines another
// shell saved in the meantime are kept, and show up in this history too.
func (history *History) Save() humane.Error {
	if history.path == "" || len(history.unsaved) == 0 {
		return nil
	}

	advice := []string{
		"Check that the directory exists and is writable.",
		"The shell works without it; only the history of this session is lost.",
	}

	directory := filepath.Dir(history.path)
	if mkdirErr := os.MkdirAll(directory, historyDirectoryMode); mkdirErr != nil {
		return humane.Wrap(mkdirErr, fmt.Sprintf("The directory %q for the shell history could not be created.", directory), advice...)
	}

	merged, readErr := readHistory(history.path)
	if readErr != nil {
		return readErr
	}

	for _, line := range history.unsaved {
		merged = appendLine(merged, line)
	}

	if writeErr := replaceFile(history.path, merged, advice); writeErr != nil {
		return writeErr
	}

	history.entries = merged
	history.unsaved = nil

	return nil
}

// replaceFile writes lines to a uniquely named temporary file next to path
// and renames it over path, so readers never see a half-written file and
// two writers never share a temporary file.
func replaceFile(path string, lines []string, advice []string) humane.Error {
	problem := fmt.Sprintf("The shell history %q could not be written.", path)

	temporary, createErr := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if createErr != nil {
		return humane.Wrap(createErr, problem, advice...)
	}

	content := strings.Join(lines, "\n")
	if content != "" {
		content += "\n"
	}

	_, writeErr := temporary.WriteString(content)
	closeErr := temporary.Close()

	failure := errors.Join(writeErr, closeErr, os.Chmod(temporary.Name(), historyFileMode))
	if failure == nil {
		failure = os.Rename(temporary.Name(), path)
	}

	if failure != nil {
		_ = os.Remove(temporary.Name())

		return humane.Wrap(failure, problem, advice...)
	}

	return nil
}

// Add records a line. Blank lines are ignored.
func (history *History) Add(line string) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return
	}

	history.entries = appendLine(history.entries, trimmed)
	history.unsaved = append(history.unsaved, trimmed)
}

// appendLine adds a line to a list the way a history keeps them: an older
// copy of the line is dropped, and only the newest lines up to the limit
// stay.
func appendLine(entries []string, line string) []string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return entries
	}

	kept := make([]string, 0, len(entries)+1)

	for _, entry := range entries {
		if entry != trimmed {
			kept = append(kept, entry)
		}
	}

	kept = append(kept, trimmed)

	if overflow := len(kept) - historyLimit; overflow > 0 {
		kept = append([]string{}, kept[overflow:]...)
	}

	return kept
}

// Len returns the number of lines.
func (history *History) Len() int {
	return len(history.entries)
}

// Entries returns the lines, oldest first.
func (history *History) Entries() []string {
	return append([]string{}, history.entries...)
}

// At returns the line at an index counted from the oldest, and whether the
// index exists.
func (history *History) At(index int) (string, bool) {
	if index < 0 || index >= len(history.entries) {
		return "", false
	}

	return history.entries[index], true
}

// SearchBackward finds the newest line before index that contains the
// query, ignoring case. It returns the line's index, or -1.
func (history *History) SearchBackward(query string, before int) int {
	wanted := strings.ToLower(query)

	for index := min(before, len(history.entries)) - 1; index >= 0; index-- {
		if strings.Contains(strings.ToLower(history.entries[index]), wanted) {
			return index
		}
	}

	return -1
}
