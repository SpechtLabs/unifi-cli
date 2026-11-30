// Package skeleton renders the placeholder shown where content is still
// loading: faint bars of uneven length, like the lines of the content to
// come, so a screen keeps its shape while its data arrives.
package skeleton

import (
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// shares are the widths of the rows in percent of the width, repeated down
// the block.
var shares = []int{62, 88, 45, 74} //nolint:gochecknoglobals // immutable lookup table

// percent is the base of the shares.
const percent = 100

// Render draws placeholder rows at most width cells wide and exactly height
// lines tall. A width or height of zero or less yields the empty string.
func Render(skeletonTheme theme.Theme, width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}

	style := skeletonTheme.Style(theme.ToneSubtle)
	rows := make([]string, 0, height)

	for row := range height {
		cells := max(1, width*shares[row%len(shares)]/percent)
		rows = append(rows, style.Render(strings.Repeat(skeletonTheme.Glyphs.BarEmpty, cells)))
	}

	return strings.Join(rows, "\n")
}
