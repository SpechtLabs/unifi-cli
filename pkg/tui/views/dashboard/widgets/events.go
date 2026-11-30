package widgets

import (
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/status"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// events lists the most recent entries of the system log.
type events struct{}

// eventsHeight is the number of lines the widget prefers when its optionLimit
// option leaves the count to the panel.
const eventsHeight = 8

func (events) Type() string { return "events" }

func (events) Sources() []dashboard.Part { return []dashboard.Part{dashboard.PartEvents} }

func (events) Title() string { return "Events" }
func (events) Grows() bool   { return false }
func (events) Listing() bool { return true }

func (events) Description() string {
	return "Recent events with severity marks, newest first"
}

func (events) Settings() []widget.Setting {
	return []widget.Setting{
		{Name: optionLimit, Description: "number of events shown; 0 fills the panel", Default: "0"},
		{Name: "category", Description: "only events of one category: device, client, security, admin, update or system"},
	}
}

func (events) Height(snapshot dashboard.Snapshot, _ int, options widget.Options) int {
	limit := options.Int(optionLimit, 0)
	if limit <= 0 {
		limit = eventsHeight
	}

	return clampLimit(limit, len(selectEvents(snapshot.Events, options)))
}

func (events) Frame(_ theme.Theme, snapshot dashboard.Snapshot, _ int, options widget.Options) widget.Frame {
	critical, warnings := 0, 0

	for _, event := range selectEvents(snapshot.Events, options) {
		switch event.Severity {
		case api.SeverityCritical:
			critical++
		case api.SeverityWarning:
			warnings++
		case api.SeverityInfo:
		}
	}

	frame := widget.Frame{Footer: options.String("category", "")}

	switch {
	case critical > 0:
		frame.Subtitle, frame.SubtitleTone = plural(critical, "critical", "critical"), theme.ToneDanger
	case warnings > 0:
		frame.Subtitle, frame.SubtitleTone = plural(warnings, "warning", "warnings"), theme.ToneWarning
	case len(snapshot.Events) > 0:
		frame.Subtitle = "all clear"
	}

	return frame
}

func (events) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, height int, options widget.Options) string {
	if failed := failure(widgetTheme, snapshot, width, dashboard.PartEvents); failed != "" {
		return failed
	}

	selected := selectEvents(snapshot.Events, options)

	limit := options.Int(optionLimit, 0)
	if limit <= 0 || limit > height {
		limit = height
	}

	selected = selected[:min(len(selected), max(0, limit))]
	rows := make([][]table.Cell, 0, len(selected))

	for _, event := range selected {
		tone := severityTone(event.Severity)

		messageTone := theme.ToneText
		if event.Severity == api.SeverityCritical {
			messageTone = tone
		}

		rows = append(rows, []table.Cell{
			table.Toned(status.Glyph(widgetTheme.Glyphs, tone), tone),
			table.Toned(format.Since(snapshot.FetchedAt, event.Time), theme.ToneMuted),
			table.Toned(event.Message, messageTone),
		})
	}

	return table.New(widgetTheme,
		table.WithColumns(table.Column{Header: ""}, table.Column{Header: "When", Align: table.Right}, table.Column{Header: "Event", Flex: true}),
		table.WithRows(rows...),
		table.WithoutHeader(true),
		table.WithEmptyMessage("No recent events."),
	).Render(width)
}

// selectEvents applies the "category" option.
func selectEvents(all []api.Event, options widget.Options) []api.Event {
	category := strings.ToLower(options.String("category", ""))
	if category == "" || category == "all" {
		return all
	}

	selected := make([]api.Event, 0, len(all))

	for _, event := range all {
		if string(event.Category) == category {
			selected = append(selected, event)
		}
	}

	return selected
}

// severityTone maps an event's severity onto a tone.
func severityTone(severity api.EventSeverity) theme.Tone {
	switch severity {
	case api.SeverityCritical:
		return theme.ToneDanger
	case api.SeverityWarning:
		return theme.ToneWarning
	case api.SeverityInfo:
		return theme.ToneInfo
	}

	return theme.ToneMuted
}
