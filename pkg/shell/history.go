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

// defaultHistoryLimit is the number of lines a history keeps.
const defaultHistoryLimit = 1000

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

// WithHistoryLimit caps the number of lines kept.
func WithHistoryLimit(limit int) HistoryOption {
	return func(history *History) { history.limit = limit }
}

// History is the list of lines entered in the shell, oldest first. It drops
// immediate repetitions, moves a repeated older line to the end, and keeps
// at most its limit of lines.
type History struct {
	path    string
	limit   int
	entries []string
	paused  bool
}

// NewHistory returns an empty history. Without WithHistoryFile it lives in
// memory only.
func NewHistory(optionFunctions ...HistoryOption) *History {
	history := &History{limit: defaultHistoryLimit}

	for _, option := range optionFunctions {
		if option != nil {
			option(history)
		}
	}

	if history.limit <= 0 {
		history.limit = defaultHistoryLimit
	}

	return history
}

// Load reads the history file. A missing file is an empty history.
func (history *History) Load() humane.Error {
	if history.path == "" {
		return nil
	}

	file, openErr := os.Open(history.path)
	if errors.Is(openErr, fs.ErrNotExist) {
		return nil
	}

	if openErr != nil {
		return humane.Wrap(openErr, fmt.Sprintf("The shell history %q could not be read.", history.path),
			"Check the permissions of the file.",
			"The shell works without it; the history of this session is kept in memory.")
	}

	defer func() { _ = file.Close() }()

	history.entries = history.entries[:0]

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		history.append(scanner.Text())
	}

	if scanErr := scanner.Err(); scanErr != nil {
		return humane.Wrap(scanErr, fmt.Sprintf("The shell history %q could not be read completely.", history.path),
			"Delete the file to start with an empty history.")
	}

	return nil
}

// Save writes the history file, replacing it atomically.
func (history *History) Save() humane.Error {
	if history.path == "" {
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

	content := strings.Join(history.entries, "\n")
	if content != "" {
		content += "\n"
	}

	temporary := history.path + ".tmp"
	if writeErr := os.WriteFile(temporary, []byte(content), historyFileMode); writeErr != nil {
		return humane.Wrap(writeErr, fmt.Sprintf("The shell history %q could not be written.", history.path), advice...)
	}

	if renameErr := os.Rename(temporary, history.path); renameErr != nil {
		return humane.Wrap(renameErr, fmt.Sprintf("The shell history %q could not be replaced.", history.path), advice...)
	}

	return nil
}

// Pause stops recording until Resume. Use it around input that must not be
// remembered, such as the answer to a secret prompt.
func (history *History) Pause() {
	history.paused = true
}

// Resume records lines again.
func (history *History) Resume() {
	history.paused = false
}

// Add records a line. Blank lines are ignored.
func (history *History) Add(line string) {
	if history.paused {
		return
	}

	history.append(line)
}

// append adds a line without regard to pausing.
func (history *History) append(line string) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return
	}

	kept := make([]string, 0, len(history.entries)+1)

	for _, entry := range history.entries {
		if entry != trimmed {
			kept = append(kept, entry)
		}
	}

	kept = append(kept, trimmed)
	history.entries = kept

	if overflow := len(history.entries) - history.limit; overflow > 0 {
		history.entries = append([]string{}, history.entries[overflow:]...)
	}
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
