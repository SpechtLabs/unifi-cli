package events

import (
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/status"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// categoryWidth is the width of the category column of a line: the longest
// category name.
const categoryWidth = len("security")

// Line renders one event on one line, with fixed-width leading columns so
// that lines printed one at a time still align:
//
//	2026-03-01 14:02:11  ● device    AP Garden was disconnected.
func Line(lineTheme theme.Theme, event api.Event, width int, options Options) string {
	tone := SeverityTone(event.Severity)

	lead := string(event.Category)
	leadTone := CategoryTone(event.Category)

	if options.Audit {
		lead, leadTone = format.OrPlaceholder(event.Actor), theme.ToneText
	}

	line := lineTheme.Style(theme.ToneMuted).Render(format.Timestamp(event.Time, options.Now.Location())) + "  " +
		status.Mark(lineTheme, tone) + " " +
		lineTheme.Style(leadTone).Render(format.PadRight(lead, categoryWidth)) + "  " +
		lineTheme.Style(messageTone(event.Severity)).Render(event.Message)

	// Most messages name their subject; repeating it would only push the
	// line past the edge of the terminal.
	if event.Subject != "" && !strings.Contains(event.Message, event.Subject) {
		line += "  " + lineTheme.Style(theme.ToneMuted).Render(event.Subject)
	}

	if width <= 0 {
		return line
	}

	return format.Truncate(line, width, lineTheme.Glyphs.Ellipsis)
}
