package logging_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/logging"
)

// readRecords parses a JSON-lines log file.
func readRecords(t *testing.T, path string) []map[string]any {
	t.Helper()

	file, openErr := os.Open(path)
	if openErr != nil {
		t.Fatalf("open log: %v", openErr)
	}
	defer func() { _ = file.Close() }()

	records := []map[string]any{}
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		record := map[string]any{}
		if decodeErr := json.Unmarshal(scanner.Bytes(), &record); decodeErr != nil {
			t.Fatalf("log line is not JSON: %q: %v", scanner.Text(), decodeErr)
		}

		records = append(records, record)
	}

	return records
}

func TestParseLevel(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		input     string
		want      slog.Level
		wantError bool
	}{
		{name: "debug", input: "debug", want: slog.LevelDebug},
		{name: "info", input: "info", want: slog.LevelInfo},
		{name: "warn", input: "warn", want: slog.LevelWarn},
		{name: "warning alias", input: "warning", want: slog.LevelWarn},
		{name: "error", input: "error", want: slog.LevelError},
		{name: "upper case", input: "DEBUG", want: slog.LevelDebug},
		{name: "padded", input: " Error ", want: slog.LevelError},
		{name: "empty", input: "", want: slog.LevelInfo, wantError: true},
		{name: "unknown", input: "trace", want: slog.LevelInfo, wantError: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, parseErr := logging.ParseLevel(tc.input)
			if got != tc.want {
				t.Errorf("ParseLevel(%q) = %v, want %v", tc.input, got, tc.want)
			}

			if (parseErr != nil) != tc.wantError {
				t.Fatalf("ParseLevel(%q) error = %v, wantError %v", tc.input, parseErr, tc.wantError)
			}

			if parseErr == nil {
				return
			}

			advice := strings.Join(parseErr.Advice(), " ")
			if !strings.Contains(advice, "debug, info, warn, error") {
				t.Errorf("advice %q does not list the valid levels", advice)
			}
		})
	}

	for _, name := range logging.Levels() {
		if _, parseErr := logging.ParseLevel(name); parseErr != nil {
			t.Errorf("Levels() offers %q but ParseLevel rejects it", name)
		}
	}
}

func TestWritesJSONLines(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "state", "unifi.log")
	log := logging.New(path)

	if openErr := log.Err(); openErr != nil {
		t.Fatalf("Err: %v", openErr)
	}

	if log.Path() != path {
		t.Errorf("Path() = %q, want %q", log.Path(), path)
	}

	log.Logger().Debug("hidden at the default level")
	log.Logger().Info("request finished", "method", "GET", "status", 200)
	log.Logger().Error("request failed", "api_key", "super-secret")

	if closeErr := log.Close(); closeErr != nil {
		t.Fatalf("Close: %v", closeErr)
	}

	if closeErr := log.Close(); closeErr != nil {
		t.Fatalf("second Close: %v", closeErr)
	}

	records := readRecords(t, path)
	if len(records) != 2 {
		t.Fatalf("log holds %d records, want 2: %v", len(records), records)
	}

	if records[0]["msg"] != "request finished" || records[0]["method"] != "GET" || records[0]["status"] != float64(200) {
		t.Errorf("first record = %v", records[0])
	}

	if records[1]["level"] != "ERROR" || records[1]["api_key"] != logging.Redacted {
		t.Errorf("second record = %v", records[1])
	}

	if runtime.GOOS == "windows" {
		return
	}

	info, statErr := os.Stat(path)
	if statErr != nil {
		t.Fatalf("stat: %v", statErr)
	}

	if info.Mode().Perm() != 0o600 {
		t.Errorf("log file mode = %04o, want 0600", info.Mode().Perm())
	}
}

func TestLevelOption(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		level slog.Level
		want  []string
	}{
		{name: "debug", level: slog.LevelDebug, want: []string{"d", "i", "w", "e"}},
		{name: "info", level: slog.LevelInfo, want: []string{"i", "w", "e"}},
		{name: "warn", level: slog.LevelWarn, want: []string{"w", "e"}},
		{name: "error", level: slog.LevelError, want: []string{"e"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "unifi.log")
			log := logging.New(path, logging.WithLevel(tc.level), nil)

			log.Logger().Debug("d")
			log.Logger().Info("i")
			log.Logger().Warn("w")
			log.Logger().Error("e")

			if closeErr := log.Close(); closeErr != nil {
				t.Fatalf("Close: %v", closeErr)
			}

			records := readRecords(t, path)
			got := make([]string, 0, len(records))

			for _, record := range records {
				got = append(got, record["msg"].(string))
			}

			if !slices.Equal(got, tc.want) {
				t.Errorf("logged %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMirror(t *testing.T) {
	t.Parallel()

	var mirror bytes.Buffer

	path := filepath.Join(t.TempDir(), "unifi.log")
	log := logging.New(path, logging.WithMirror(&mirror))

	log.Logger().Info("signing in", "user", "demo@example.com", "password", "hunter2")

	if closeErr := log.Close(); closeErr != nil {
		t.Fatalf("Close: %v", closeErr)
	}

	mirrored := mirror.String()
	for _, want := range []string{"signing in", "user=demo@example.com", "password=[redacted]"} {
		if !strings.Contains(mirrored, want) {
			t.Errorf("mirror %q lacks %q", mirrored, want)
		}
	}

	if strings.Contains(mirrored, "hunter2") {
		t.Errorf("secret leaked to the mirror: %s", mirrored)
	}

	records := readRecords(t, path)
	if len(records) != 1 || records[0]["password"] != logging.Redacted {
		t.Errorf("file records = %v", records)
	}
}

func TestUnopenableFile(t *testing.T) {
	t.Parallel()

	blocker := filepath.Join(t.TempDir(), "blocker")
	if writeErr := os.WriteFile(blocker, nil, 0o600); writeErr != nil {
		t.Fatalf("seed: %v", writeErr)
	}

	cases := []struct {
		name       string
		path       string
		wantAdvice string
	}{
		{name: "directory is a file", path: filepath.Join(blocker, "unifi.log"), wantAdvice: "XDG_STATE_HOME"},
		{name: "path is a directory", path: t.TempDir(), wantAdvice: "writable"},
		{name: "empty path", path: "", wantAdvice: "`unifi config path`"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var mirror bytes.Buffer

			log := logging.New(tc.path, logging.WithMirror(&mirror))

			openErr := log.Err()
			if openErr == nil {
				t.Fatal("Err() is nil for an unopenable log file")
			}

			if !strings.Contains(strings.Join(openErr.Advice(), " "), tc.wantAdvice) {
				t.Errorf("advice %q does not contain %q", openErr.Advice(), tc.wantAdvice)
			}

			if log.Logger() == nil {
				t.Fatal("Logger() is nil")
			}

			log.Logger().Info("still usable")

			if !strings.Contains(mirror.String(), "still usable") {
				t.Errorf("mirror did not receive the record: %q", mirror.String())
			}

			if log.Path() != "" {
				t.Errorf("Path() = %q, want empty", log.Path())
			}

			if closeErr := log.Close(); closeErr != nil {
				t.Errorf("Close: %v", closeErr)
			}
		})
	}

	// Without a mirror the logger discards silently.
	silent := logging.New("")
	silent.Logger().Error("dropped")

	if silent.Logger().Enabled(context.Background(), slog.LevelError) {
		t.Error("a log without file and mirror should discard")
	}
}

func TestRotation(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		maxFiles  int
		wantFiles []string
	}{
		{name: "keeps three files", maxFiles: 3, wantFiles: []string{"unifi.log", "unifi.log.1", "unifi.log.2"}},
		{name: "keeps two files", maxFiles: 2, wantFiles: []string{"unifi.log", "unifi.log.1"}},
		{name: "keeps only the current file", maxFiles: 1, wantFiles: []string{"unifi.log"}},
	}

	const maxSize = 1024

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			directory := t.TempDir()
			path := filepath.Join(directory, "unifi.log")
			log := logging.New(path, logging.WithMaxSize(maxSize), logging.WithMaxFiles(tc.maxFiles))
			padding := strings.Repeat("x", 100)

			const total = 200
			for sequence := range total {
				log.Logger().Info("line", "sequence", sequence, "padding", padding)
			}

			if writeErr := log.Err(); writeErr != nil {
				t.Fatalf("Err after writing: %v", writeErr)
			}

			if closeErr := log.Close(); closeErr != nil {
				t.Fatalf("Close: %v", closeErr)
			}

			entries, readErr := os.ReadDir(directory)
			if readErr != nil {
				t.Fatalf("read directory: %v", readErr)
			}

			names := make([]string, 0, len(entries))
			for _, entry := range entries {
				names = append(names, entry.Name())
			}

			if !slices.Equal(names, tc.wantFiles) {
				t.Fatalf("files = %v, want %v", names, tc.wantFiles)
			}

			// Oldest file first: the sequence numbers must be contiguous
			// and end with the last record written.
			sequences := []int{}

			for _, name := range slices.Backward(names) {
				info, statErr := os.Stat(filepath.Join(directory, name))
				if statErr != nil {
					t.Fatalf("stat: %v", statErr)
				}

				if info.Size() > maxSize {
					t.Errorf("%s is %d bytes, above the limit of %d", name, info.Size(), maxSize)
				}

				for _, record := range readRecords(t, filepath.Join(directory, name)) {
					sequences = append(sequences, int(record["sequence"].(float64)))
				}
			}

			if len(sequences) == 0 || sequences[len(sequences)-1] != total-1 {
				t.Fatalf("newest record is not the last one written: %v", sequences)
			}

			for index := 1; index < len(sequences); index++ {
				if sequences[index] != sequences[index-1]+1 {
					t.Fatalf("records out of order or lost across rotation: %v", sequences)
				}
			}
		})
	}
}

func TestAppendsToExistingFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "unifi.log")

	for _, message := range []string{"first run", "second run"} {
		log := logging.New(path)
		log.Logger().Info(message)

		if closeErr := log.Close(); closeErr != nil {
			t.Fatalf("Close: %v", closeErr)
		}
	}

	records := readRecords(t, path)
	if len(records) != 2 || records[0]["msg"] != "first run" || records[1]["msg"] != "second run" {
		t.Errorf("records = %v", records)
	}
}

func TestLoggingAfterCloseIsDropped(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "unifi.log")
	log := logging.New(path)

	if closeErr := log.Close(); closeErr != nil {
		t.Fatalf("Close: %v", closeErr)
	}

	log.Logger().Info("too late")

	if len(readRecords(t, path)) != 0 {
		t.Error("a record was written after Close")
	}
}

func TestConcurrentLogging(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "unifi.log")
	log := logging.New(path, logging.WithMaxSize(1<<20))

	const (
		writers = 8
		lines   = 50
	)

	var group sync.WaitGroup
	for writer := range writers {
		group.Go(func() {
			for line := range lines {
				log.Logger().Info("concurrent", "writer", writer, "line", line)
			}
		})
	}

	group.Wait()

	if closeErr := log.Close(); closeErr != nil {
		t.Fatalf("Close: %v", closeErr)
	}

	if got := len(readRecords(t, path)); got != writers*lines {
		t.Errorf("log holds %d records, want %d", got, writers*lines)
	}
}
