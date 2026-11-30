// Package componenttest holds the assertions every component test shares:
// that a rendering never exceeds the width or height it was given, and that
// the ASCII glyph set yields nothing but ASCII.
package componenttest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// AssertFits fails the test when any line of rendered is wider than width
// cells. A width of zero or less means unlimited and always passes.
func AssertFits(t *testing.T, rendered string, width int) {
	t.Helper()

	if width <= 0 {
		return
	}

	for index, line := range strings.Split(rendered, "\n") {
		if got := ansi.StringWidth(line); got > width {
			t.Errorf("line %d is %d cells wide, want at most %d: %q", index+1, got, width, ansi.Strip(line))
		}
	}
}

// AssertHeight fails the test when rendered does not have exactly height
// lines.
func AssertHeight(t *testing.T, rendered string, height int) {
	t.Helper()

	if got := strings.Count(rendered, "\n") + 1; got != height {
		t.Errorf("rendering has %d lines, want %d", got, height)
	}
}

// AssertRectangular fails the test when the lines of rendered are not all
// exactly width cells wide, as blocks composed side by side must be.
func AssertRectangular(t *testing.T, rendered string, width int) {
	t.Helper()

	for index, line := range strings.Split(rendered, "\n") {
		if got := ansi.StringWidth(line); got != width {
			t.Errorf("line %d is %d cells wide, want exactly %d: %q", index+1, got, width, ansi.Strip(line))
		}
	}
}

// Widths lists the narrow widths every component is rendered at to prove it
// degrades without panicking or overflowing.
func Widths() []int {
	return []int{1, 2, 3, 5, 8, 13, 21, 34}
}

// AssertGlyphs fails the test when a rendering made with a theme of the
// ASCII glyph set contains a symbol outside 7-bit ASCII: with that set a
// component must not draw a single box-drawing, block, arrow or other
// non-ASCII mark of its own. Renderings made with other glyph sets always
// pass.
func AssertGlyphs(t *testing.T, renderedWith theme.Theme, rendered string) {
	t.Helper()

	if renderedWith.Glyphs.Set != theme.GlyphsASCII {
		return
	}

	AssertASCII(t, rendered)
}

// foreignGlyph reports whether a rune is something a component drew that
// the ASCII glyph set forbids: any non-ASCII rune that is not a letter, a
// mark or a digit. Letters are let through because they can only come from
// the data, such as a device named in Japanese, which is the user's to
// choose and not a glyph.
func foreignGlyph(char rune) bool {
	if char <= unicode.MaxASCII {
		return false
	}

	return !unicode.IsLetter(char) && !unicode.IsMark(char) && !unicode.IsDigit(char)
}

// firstForeign returns the first rune of a line that the ASCII glyph set
// forbids, and whether there is one.
func firstForeign(line string) (rune, bool) {
	for _, char := range line {
		if foreignGlyph(char) {
			return char, true
		}
	}

	return 0, false
}

// AssertASCII fails the test when rendered contains a symbol outside 7-bit
// ASCII, naming the first offender of every line. Letters of other scripts
// pass: see foreignGlyph.
func AssertASCII(t *testing.T, rendered string) {
	t.Helper()

	for index, line := range strings.Split(ansi.Strip(rendered), "\n") {
		if char, found := firstForeign(line); found {
			t.Errorf("line %d contains the non-ASCII rune %q: %q", index+1, char, line)
		}
	}
}

// AssertASCIIGoldens fails the test when a golden of the ASCII theme holds
// a non-ASCII rune: every testdata/*.ascii file with "ascii" in its name,
// which is how the goldens rendered with tuitest.ASCIITheme are named. It
// fails as well when the package has no such golden, so that a renamed
// golden cannot silently drop out of the check.
func AssertASCIIGoldens(t *testing.T) {
	t.Helper()

	paths, globErr := filepath.Glob(filepath.Join("testdata", "*ascii*.ascii"))
	if globErr != nil || len(paths) == 0 {
		t.Fatalf("no golden of the ASCII theme found under testdata (%v)", globErr)
	}

	for _, path := range paths {
		content, readErr := os.ReadFile(path) //nolint:gosec // G304: the path comes from a glob over the test's own testdata directory
		if readErr != nil {
			t.Errorf("reading %s: %v", path, readErr)

			continue
		}

		for index, line := range strings.Split(string(content), "\n") {
			if char, found := firstForeign(line); found {
				t.Errorf("%s line %d contains the non-ASCII rune %q: %q", path, index+1, char, line)
			}
		}
	}
}
