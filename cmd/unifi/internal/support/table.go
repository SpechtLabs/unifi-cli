package support

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Table renders a table for where the output goes. On a terminal it is fit
// to the width: the table leaves out its least important columns, and when
// that happened in the wide form, which promises everything, a muted note on
// the diagnostics stream says how many are hidden and how to see them.
// Output that is not a terminal has no width to fit, so every column is
// rendered in full, for pagers, files and other programs.
func (scope *Scope) Table(rendered table.Table) string {
	hidden := rendered.Hidden(scope.Width)
	if hidden > 0 && scope.Wide() {
		scope.Note(scope.Theme.Style(theme.ToneMuted).Render(
			fmt.Sprintf("%s hidden; widen the terminal or pipe the output.", format.Plural(hidden, "column", "columns"))))
	}

	return rendered.Render(scope.Width)
}

// CheckLimit validates a --limit value: zero means no limit, a negative
// number means nothing and is refused instead of being ignored. things names
// what is listed, as in "clients".
func CheckLimit(limit int, things string) humane.Error {
	if limit >= 0 {
		return nil
	}

	return humane.New(fmt.Sprintf("`--limit %d` is not a number of %s.", limit, things),
		"Give a positive number, as in `--limit 10`, or leave the flag out to list everything.")
}
