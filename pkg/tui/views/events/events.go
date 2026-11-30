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

// messageWidth is the narrowest the message column is truncated to before
// less important columns are left out: first the subject, which the message
// names anyway, then the category.
const messageWidth = 40

// subjectWidth is the narrowest the subject column is truncated to before
// it is left out: half a name names nothing.
const subjectWidth = 16

// The priorities of the columns that may be left out; lower goes first.
const (
	priorityKey = iota + 1
	priorityActor
	priorityTimestamp
	prioritySubject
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

// List renders events as a table at a width; see Table.
func List(listTheme theme.Theme, events []api.Event, width int, options Options) string {
	return Table(listTheme, events, options).Render(width)
}

// Table returns the event table, in the order the events are given. Its
// first time column, AGE, says how long ago an event happened; the wide form
// adds TIME, the moment itself.
//
// Rendered at the width of a terminal the table shortens long messages to a
// readable minimum and then leaves out the columns that do not fit: in the
// wide form the event key first, then the actor and the timestamp; in every
// form the subject and then the category. Rendered without a width it shows
// every column in full.
func Table(listTheme theme.Theme, events []api.Event, options Options) table.Table {
	columns := []table.Column{{Header: ""}, {Header: "Age", Align: table.Right}}

	if options.Wide {
		columns = append(columns, table.Column{Header: "Time", Priority: priorityTimestamp})
	}

	if options.Audit {
		columns = append(columns, table.Column{Header: "Actor"})
	} else {
		columns = append(columns, table.Column{Header: "Category", Priority: priorityCategory})
	}

	columns = append(columns,
		table.Column{Header: "Message", Flex: true, MinWidth: messageWidth},
		table.Column{Header: "Subject", Flex: true, MinWidth: subjectWidth, Priority: prioritySubject},
	)

	if options.Wide {
		if !options.Audit {
			columns = append(columns, table.Column{Header: "Actor", Priority: priorityActor})
		}

		columns = append(columns, table.Column{Header: "Key", Priority: priorityKey})
	}

	rows := make([][]table.Cell, 0, len(events))
	for _, event := range events {
		rows = append(rows, row(listTheme, event, options))
	}

	return table.New(listTheme,
		table.WithColumns(columns...),
		table.WithRows(rows...),
		table.WithEmptyMessage("No events match."),
	)
}

// row renders one event.
func row(listTheme theme.Theme, event api.Event, options Options) []table.Cell {
	tone := SeverityTone(event.Severity)

	cells := []table.Cell{
		table.Toned(status.Glyph(listTheme.Glyphs, tone), tone),
		table.Toned(format.Since(options.Now, event.Time), theme.ToneMuted),
	}

	if options.Wide {
		cells = append(cells, table.Toned(format.Timestamp(event.Time, options.Now.Location()), theme.ToneMuted))
	}

	if options.Audit {
		cells = append(cells, table.Text(format.OrPlaceholder(event.Actor)))
	} else {
		cells = append(cells, table.Toned(format.OrPlaceholder(string(event.Category)), CategoryTone(event.Category)))
	}

	cells = append(cells,
		table.Toned(event.Message, messageTone(event.Severity)),
		table.Toned(format.OrPlaceholder(event.Subject), theme.ToneMuted),
	)

	if options.Wide {
		if !options.Audit {
			cells = append(cells, table.Toned(format.OrPlaceholder(event.Actor), theme.ToneMuted))
		}

		cells = append(cells, table.Toned(format.OrPlaceholder(event.Key), theme.ToneSubtle))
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
