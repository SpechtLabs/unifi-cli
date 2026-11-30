// Package componenttest holds the assertions every component test shares:
// that a rendering never exceeds the width or height it was given.
package componenttest

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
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
