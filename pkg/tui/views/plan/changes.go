package plan

import (
	"strconv"
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/resources"
)

// maxValueWidth is the widest a single value is shown before it is cut.
const maxValueWidth = 72

// Changes draws field changes one per line, marked like a diff: `+` for a
// field that was added, `-` for one that was removed and `~` for one whose
// value changed, shown as old → new. A change too long for the width puts
// its values on a line of their own.
func Changes(changesTheme theme.Theme, changes []manifest.Change, width int) string {
	lines := make([]string, 0, len(changes))

	for _, change := range changes {
		lines = append(lines, changeLines(changesTheme, change, indent, width)...)
	}

	return format.Clamp(strings.Join(lines, "\n"), width, changesTheme.Glyphs.Ellipsis)
}

// changeLines draws one field change, indented by margin.
func changeLines(changeTheme theme.Theme, change manifest.Change, margin string, width int) []string {
	muted := changeTheme.Style(theme.ToneMuted)
	added := changeTheme.Style(theme.ToneSuccess)
	removed := changeTheme.Style(theme.ToneDanger)
	ellipsis := changeTheme.Glyphs.Ellipsis

	mark, markStyle, value := "~", changeTheme.Style(theme.ToneWarning), ""

	switch {
	case change.Old == nil:
		mark, markStyle = "+", added
		value = added.Render(valueText(change.New, ellipsis))
	case change.New == nil:
		mark, markStyle = "-", removed
		value = removed.Render(valueText(change.Old, ellipsis))
	default:
		value = removed.Render(valueText(change.Old, ellipsis)) +
			muted.Render(" "+changeTheme.Glyphs.ArrowRight+" ") +
			added.Render(valueText(change.New, ellipsis))
	}

	if change.Secret {
		value += muted.Render(" (changed)")
	}

	head := margin + markStyle.Bold(true).Render(mark) + " " + changeTheme.Style(theme.ToneText).Render(change.Path) + muted.Render(":")

	if width > 0 && format.Width(head)+1+format.Width(value) > width {
		return []string{head, margin + indent + indent + value}
	}

	return []string{head + " " + value}
}

// wrapped breaks text into lines that fit the width after a margin; the
// lines after the first are indented by hang further cells.
func wrapped(text, margin string, hang, width int) []string {
	if width <= 0 {
		return []string{margin + text}
	}

	available := max(width-len(margin)-hang, 1)
	lines := format.Wrap(text, available)

	for index, line := range lines {
		if index == 0 {
			// The first line has the hanging indent's cells to spare, but
			// wrapping all lines alike keeps the block's right edge even.
			lines[index] = margin + line
			continue
		}

		lines[index] = margin + strings.Repeat(" ", hang) + line
	}

	return lines
}

// valueText renders a value for a change line: lists in brackets, objects in
// braces, and strings quoted only when they would otherwise be invisible or
// ambiguous.
func valueText(value any, ellipsis string) string {
	text := ""

	switch typed := value.(type) {
	case string:
		text = typed
		if typed == "" || typed != strings.TrimSpace(typed) {
			text = strconv.Quote(typed)
		}
	case []any:
		text = "[" + resources.Compact(typed) + "]"
	case map[string]any:
		text = "{" + objectText(typed) + "}"
	default:
		text = resources.Compact(value)
	}

	return format.Truncate(text, maxValueWidth, ellipsis)
}

// objectText renders an object's fields as "key: value" pairs.
func objectText(object map[string]any) string {
	changes := manifest.Compare(nil, object)
	pairs := make([]string, 0, len(changes))

	for _, change := range changes {
		pairs = append(pairs, change.Path+": "+resources.Compact(change.New))
	}

	return strings.Join(pairs, ", ")
}

// Applied draws the confirmation of a change that was made: a success
// headline with the changed fields below it.
func Applied(appliedTheme theme.Theme, headline string, changes []manifest.Change, width int) string {
	return layout.Rows(0, notice.Success(appliedTheme, headline).Render(width), Changes(appliedTheme, changes, width))
}

// Pending draws a change that was not made, as a dry run shows it: a neutral
// headline with the fields that would change below it.
func Pending(pendingTheme theme.Theme, headline string, changes []manifest.Change, width int) string {
	return layout.Rows(0, notice.Info(pendingTheme, headline).Render(width), Changes(pendingTheme, changes, width))
}
