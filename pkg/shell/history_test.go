package shell_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"sync"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/shell"
)

func TestHistoryAdd(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  []string
	}{
		{name: "keeps the order", lines: []string{"a", "b", "c"}, want: []string{"a", "b", "c"}},
		{name: "ignores blank lines", lines: []string{"a", "", "   ", "b"}, want: []string{"a", "b"}},
		{name: "trims lines", lines: []string{"  show devices  "}, want: []string{"show devices"}},
		{name: "drops immediate repetitions", lines: []string{"a", "a", "a"}, want: []string{"a"}},
		{name: "moves a repeated line to the end", lines: []string{"a", "b", "c", "a"}, want: []string{"b", "c", "a"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			history := shell.NewHistory()
			for _, line := range tc.lines {
				history.Add(line)
			}

			if got := history.Entries(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("entries = %q, want %q", got, tc.want)
			}

			if history.Len() != len(tc.want) {
				t.Errorf("Len() = %d, want %d", history.Len(), len(tc.want))
			}
		})
	}
}

func TestHistoryDefaultLimit(t *testing.T) {
	history := shell.NewHistory()
	for index := range 1200 {
		history.Add("line " + strconv.Itoa(index))
	}

	if history.Len() != 1000 {
		t.Fatalf("Len() = %d, want the cap of 1000", history.Len())
	}

	if first, _ := history.At(0); first != "line 200" {
		t.Errorf("the oldest kept line is %q", first)
	}

	if _, found := history.At(1000); found {
		t.Errorf("At past the end found a line")
	}

	if _, found := history.At(-1); found {
		t.Errorf("At(-1) found a line")
	}
}

func TestHistoryFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "history")

	first := shell.NewHistory(shell.WithHistoryFile(path))
	if loadErr := first.Load(); loadErr != nil {
		t.Fatalf("loading a missing file failed: %v", loadErr)
	}

	for _, line := range []string{"show devices", "conf t", `interface "Core Switch" NAS`, "show devices"} {
		first.Add(line)
	}

	if saveErr := first.Save(); saveErr != nil {
		t.Fatalf("save: %v", saveErr)
	}

	info, statErr := os.Stat(path)
	if statErr != nil {
		t.Fatalf("stat: %v", statErr)
	}

	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("the history file has mode %o, want 600", mode)
	}

	if _, tempErr := os.Stat(path + ".tmp"); tempErr == nil {
		t.Errorf("the temporary file was left behind")
	}

	second := shell.NewHistory(shell.WithHistoryFile(path))
	if loadErr := second.Load(); loadErr != nil {
		t.Fatalf("load: %v", loadErr)
	}

	want := []string{"conf t", `interface "Core Switch" NAS`, "show devices"}
	if got := second.Entries(); !reflect.DeepEqual(got, want) {
		t.Errorf("loaded entries = %q, want %q", got, want)
	}
}

// Two shells share one history file. Saving must merge, not overwrite: the
// lines of the other shell survive, and no temporary file is shared.
func TestHistoryFileIsSharedBetweenShells(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history")

	first := shell.NewHistory(shell.WithHistoryFile(path))
	second := shell.NewHistory(shell.WithHistoryFile(path))

	for _, history := range []*shell.History{first, second} {
		if loadErr := history.Load(); loadErr != nil {
			t.Fatalf("load: %v", loadErr)
		}
	}

	first.Add("show devices")
	second.Add("show clients")

	if saveErr := first.Save(); saveErr != nil {
		t.Fatalf("save: %v", saveErr)
	}

	if saveErr := second.Save(); saveErr != nil {
		t.Fatalf("save: %v", saveErr)
	}

	first.Add("conf t")

	if saveErr := first.Save(); saveErr != nil {
		t.Fatalf("save: %v", saveErr)
	}

	fresh := shell.NewHistory(shell.WithHistoryFile(path))
	if loadErr := fresh.Load(); loadErr != nil {
		t.Fatalf("load: %v", loadErr)
	}

	want := []string{"show devices", "show clients", "conf t"}
	if got := fresh.Entries(); !reflect.DeepEqual(got, want) {
		t.Errorf("the shared file holds %q, want %q", got, want)
	}

	// The saving shell sees what the other one saved.
	if got := first.Entries(); !reflect.DeepEqual(got, want) {
		t.Errorf("the first shell sees %q, want %q", got, want)
	}

	// Saving in parallel loses no file and leaves no temporary file behind.
	var group sync.WaitGroup

	for index := range 8 {
		group.Go(func() {
			history := shell.NewHistory(shell.WithHistoryFile(path))
			history.Add("parallel " + strconv.Itoa(index))

			if saveErr := history.Save(); saveErr != nil {
				t.Errorf("parallel save: %v", saveErr)
			}
		})
	}

	group.Wait()

	leftovers, globErr := filepath.Glob(path + ".*")
	if globErr != nil || len(leftovers) != 0 {
		t.Errorf("temporary files were left behind: %v (%v)", leftovers, globErr)
	}

	if _, statErr := os.Stat(path); statErr != nil {
		t.Errorf("the history file is gone after parallel saves: %v", statErr)
	}
}

func TestHistoryFileErrors(t *testing.T) {
	directory := t.TempDir()

	unreadable := shell.NewHistory(shell.WithHistoryFile(directory))

	loadErr := unreadable.Load()
	if loadErr == nil {
		t.Fatalf("loading a directory as history succeeded")
	}

	if len(loadErr.Advice()) == 0 {
		t.Errorf("the load error carries no advice")
	}

	blocker := filepath.Join(directory, "file")
	if writeErr := os.WriteFile(blocker, []byte("x"), 0o600); writeErr != nil {
		t.Fatalf("write: %v", writeErr)
	}

	unwritable := shell.NewHistory(shell.WithHistoryFile(filepath.Join(blocker, "history")))
	unwritable.Add("show devices")

	saveErr := unwritable.Save()
	if saveErr == nil {
		t.Fatalf("saving below a file succeeded")
	}

	if len(saveErr.Advice()) == 0 {
		t.Errorf("the save error carries no advice")
	}

	// A history without a file loads and saves as a no-op.
	memory := shell.NewHistory()
	if memory.Load() != nil || memory.Save() != nil {
		t.Errorf("an in-memory history failed to load or save")
	}
}

func TestHistorySearchBackward(t *testing.T) {
	history := shell.NewHistory()
	for _, line := range []string{"show devices", "conf t", "show clients", "interface Core NAS", "show version"} {
		history.Add(line)
	}

	cases := []struct {
		name   string
		query  string
		before int
		want   int
	}{
		{name: "newest match", query: "show", before: 5, want: 4},
		{name: "next older match", query: "show", before: 4, want: 2},
		{name: "oldest match", query: "show", before: 2, want: 0},
		{name: "no older match", query: "show", before: 0, want: -1},
		{name: "ignores case", query: "CORE", before: 5, want: 3},
		{name: "no match", query: "reload", before: 5, want: -1},
		{name: "before past the end", query: "conf", before: 99, want: 1},
		{name: "empty query matches the newest", query: "", before: 5, want: 4},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := history.SearchBackward(tc.query, tc.before); got != tc.want {
				t.Errorf("SearchBackward(%q, %d) = %d, want %d", tc.query, tc.before, got, tc.want)
			}
		})
	}
}

func TestExecuteRecordsHistory(t *testing.T) {
	history := shell.NewHistory()
	engine, _ := newShell(t, shell.WithHistory(history))

	if engine.History() != history {
		t.Fatalf("the shell does not use the injected history")
	}

	run(t, engine, "show version", "", "! comment", "reload Core", "y", "show version")
	engine.Execute(t.Context(), "bogus line")

	// Answers to confirmations, comments and blank lines are not commands.
	want := []string{"reload Core", "show version", "bogus line"}
	if got := history.Entries(); !reflect.DeepEqual(got, want) {
		t.Errorf("history = %q, want %q", got, want)
	}
}
