// Package events renders the controller's system log: the table shown by
// `unifi events get` and the single lines `unifi events get --follow`
// streams.
//
//	events.go  the table
//	line.go    one event per line, for following the log
package events

import (
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/status"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// timestampLayout is how absolute times are written.
const timestampLayout = "2006-01-02 15:04:05"

// messageWidth is the narrowest the message column is truncated to before
// less important columns are left out: first the subject, which the message
// names anyway, then the category.
const messageWidth = 40

// The priorities of the columns that may be left out; lower goes first.
const (
	prioritySubject = iota + 1
	priorityCategory
)

// Options tunes the event views.
type Options struct {
	// Wide adds the columns of --output wide.
	Wide bool

	// Audit shows the audit log layout: who did it comes first.
	Audit bool

	// Now is the current time, for relative times; its location is the one
	// absolute times are shown in.
	Now time.Time
}

// List renders events as a table, in the order given. On a terminal too
// narrow for every column the table leaves out the subject and then the
// category before it shortens messages below a readable length, except in
// the wide form, which always shows every column and may exceed the width.
func List(listTheme theme.Theme, events []api.Event, width int, options Options) string {
	columns := []table.Column{{Header: ""}, {Header: "Time", Align: table.Right}}

	if options.Wide {
		columns = append(columns, table.Column{Header: "When"})
	}

	if options.Audit {
		columns = append(columns, table.Column{Header: "Actor"})
	} else {
		columns = append(columns, table.Column{Header: "Category", Priority: priorityCategory})
	}

	columns = append(columns,
		table.Column{Header: "Message", Flex: true, MinWidth: messageWidth},
		table.Column{Header: "Subject", Flex: true, Priority: prioritySubject},
	)

	if options.Wide {
		if !options.Audit {
			columns = append(columns, table.Column{Header: "Actor"})
		}

		columns = append(columns, table.Column{Header: "Key"})
	}

	// The wide form shows everything in full, however wide that gets.
	if options.Wide {
		width = 0
	}

	rows := make([][]table.Cell, 0, len(events))
	for _, event := range events {
		rows = append(rows, row(listTheme, event, options))
	}

	return table.New(listTheme,
		table.WithColumns(columns...),
		table.WithRows(rows...),
		table.WithEmptyMessage("No events match."),
		table.WithEveryColumn(options.Wide),
	).Render(width)
}

// row renders one event.
func row(listTheme theme.Theme, event api.Event, options Options) []table.Cell {
	tone := SeverityTone(event.Severity)

	cells := []table.Cell{
		table.Toned(status.Glyph(listTheme.Glyphs, tone), tone),
		table.Toned(format.Since(options.Now, event.Time), theme.ToneMuted),
	}

	if options.Wide {
		cells = append(cells, table.Toned(timestamp(event.Time, options.Now), theme.ToneMuted))
	}

	if options.Audit {
		cells = append(cells, table.Text(orPlaceholder(event.Actor)))
	} else {
		cells = append(cells, table.Toned(orPlaceholder(string(event.Category)), CategoryTone(event.Category)))
	}

	cells = append(cells,
		table.Toned(event.Message, messageTone(event.Severity)),
		table.Toned(orPlaceholder(event.Subject), theme.ToneMuted),
	)

	if options.Wide {
		if !options.Audit {
			cells = append(cells, table.Toned(orPlaceholder(event.Actor), theme.ToneMuted))
		}

		cells = append(cells, table.Toned(orPlaceholder(event.Key), theme.ToneSubtle))
	}

	return cells
}

// SeverityTone maps an event severity to the tone of its mark.
func SeverityTone(severity api.EventSeverity) theme.Tone {
	switch severity {
	case api.SeverityCritical:
		return theme.ToneDanger
	case api.SeverityWarning:
		return theme.ToneWarning
	case api.SeverityInfo:
		return theme.ToneInfo
	}

	return theme.ToneInfo
}

// messageTone colors the message of events that need attention.
func messageTone(severity api.EventSeverity) theme.Tone {
	switch severity {
	case api.SeverityCritical:
		return theme.ToneDanger
	case api.SeverityWarning:
		return theme.ToneWarning
	case api.SeverityInfo:
		return theme.ToneText
	}

	return theme.ToneText
}

// CategoryTone gives every category its own quiet color, so that the eye
// can group a mixed log.
func CategoryTone(category api.EventCategory) theme.Tone {
	switch category {
	case api.CategorySecurity:
		return theme.ToneDanger
	case api.CategoryDevice:
		return theme.TonePrimary
	case api.CategoryClient:
		return theme.ToneSecondary
	case api.CategoryAdmin:
		return theme.ToneInfo
	case api.CategoryUpdate:
		return theme.ToneSuccess
	case api.CategorySystem, api.CategoryAll:
		return theme.ToneMuted
	}

	return theme.ToneMuted
}

// timestamp writes an absolute time in the location of now.
func timestamp(moment, now time.Time) string {
	if moment.IsZero() {
		return format.Placeholder
	}

	return moment.In(now.Location()).Format(timestampLayout)
}

// orPlaceholder returns the placeholder for an empty value.
func orPlaceholder(value string) string {
	if value == "" {
		return format.Placeholder
	}

	return value
}
