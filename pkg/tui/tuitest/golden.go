// Package tuitest holds the golden-file helpers shared by the component,
// view and command tests.
//
// Every rendering is pinned twice: as <name>.ascii, the text with styling
// stripped, which makes layout changes easy to review, and as <name>.ansi,
// the exact escape sequences, which pins colors and attributes so a
// component's style stays consistent. Run the tests with -update to record
// new goldens after checking that the change is intended.
package tuitest

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// update is the -update flag every test binary importing this package gets.
var update = flag.Bool("update", false, "record golden files instead of comparing against them")

// Theme returns the theme goldens are rendered with: the built-in default in
// its dark variant.
func Theme() theme.Theme {
	return theme.Default(theme.Dark)
}

// ASCIITheme returns the default theme with the ASCII glyph set and border,
// for pinning the fallback rendering.
func ASCIITheme() theme.Theme {
	fallback := theme.Default(theme.Dark)
	fallback.Glyphs = theme.GlyphsFor(theme.GlyphsASCII)

	definition := theme.Definition{Name: "ascii", Border: "ascii", Glyphs: "ascii"}
	if resolved, resolveErr := definition.Resolve(theme.Dark); resolveErr == nil {
		return resolved
	}

	return fallback
}

// Updating reports whether the test run records goldens.
func Updating() bool {
	return *update
}

// Golden compares a rendering with testdata/<name>.ascii (styling stripped)
// and testdata/<name>.ansi (exact bytes), or records both with -update.
func Golden(t *testing.T, name string, rendered string) {
	t.Helper()

	GoldenFile(t, filepath.Join("testdata", name+".ascii"), Strip(rendered))
	GoldenFile(t, filepath.Join("testdata", name+".ansi"), rendered)
}

// GoldenText compares plain output with testdata/<name>, or records it with
// -update. Use it for output that carries no styling, such as JSON and YAML.
func GoldenText(t *testing.T, name string, got string) {
	t.Helper()

	GoldenFile(t, filepath.Join("testdata", name), got)
}

// GoldenFile compares got with the file at path, or records it with -update.
func GoldenFile(t *testing.T, path string, got string) {
	t.Helper()

	if *update {
		if mkdirErr := os.MkdirAll(filepath.Dir(path), 0o750); mkdirErr != nil {
			t.Fatalf("create golden directory: %v", mkdirErr)
		}

		if writeErr := os.WriteFile(path, []byte(got), 0o600); writeErr != nil {
			t.Fatalf("write golden %s: %v", path, writeErr)
		}

		return
	}

	want, readErr := os.ReadFile(path) //nolint:gosec // G304: test helper reads a path the test itself names
	if readErr != nil {
		t.Fatalf("read golden %s: %v (run the test with -update to record it)", path, readErr)
	}

	if got != string(want) {
		t.Errorf("%s does not match the golden.\n--- got ---\n%s\n--- want ---\n%s", path, got, string(want))
	}
}

// Strip removes styling and trailing spaces, so .ascii goldens stay stable
// under editors that trim whitespace.
func Strip(rendered string) string {
	lines := strings.Split(ansi.Strip(rendered), "\n")
	for index, line := range lines {
		lines[index] = strings.TrimRight(line, " ")
	}

	return strings.Join(lines, "\n")
}
