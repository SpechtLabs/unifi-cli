package components

import (
	"fmt"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// wans lists every internet connection of the gateway with its failover
// state.
type wans struct{}

// The widths from which the WAN table gains columns.
const (
	wansQualityWidth = 44
	wansRatesWidth   = 64
	wansAddressWidth = 84
)

func (wans) Type() string { return "wans" }

func (wans) Sources() []dashboard.Part { return []dashboard.Part{dashboard.PartStats} }

func (wans) Title() string              { return "WANs" }
func (wans) Settings() []widget.Setting { return nil }
func (wans) Grows() bool                { return false }
func (wans) Listing() bool              { return true }

func (wans) Description() string {
	return "All internet connections with their failover state, latency, loss, availability and throughput"
}

func (wans) Height(snapshot dashboard.Snapshot, _ int, _ widget.Options) int {
	return len(snapshot.Stats.WANs) + 1
}

func (wans) Frame(_ theme.Theme, snapshot dashboard.Snapshot, _ int, _ widget.Options) widget.Frame {
	up := 0

	for _, wan := range snapshot.Stats.WANs {
		if wan.Up {
			up++
		}
	}

	if len(snapshot.Stats.WANs) == 0 {
		return widget.Frame{}
	}

	frame := widget.Frame{Subtitle: fmt.Sprintf("%d of %d up", up, len(snapshot.Stats.WANs)), SubtitleTone: theme.ToneSuccess}
	if up < len(snapshot.Stats.WANs) {
		frame.SubtitleTone = theme.ToneWarning
	}

	if up == 0 {
		frame.SubtitleTone = theme.ToneDanger
	}

	return frame
}

func (wans) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, _ int, _ widget.Options) string {
	if failed := failure(widgetTheme, snapshot, width, dashboard.PartStats); failed != "" {
		return failed
	}

	columns := []table.Column{{Header: "WAN"}, {Header: "State"}, {Header: "ISP", Flex: true}}
	columns = appendIf(columns, width >= wansAddressWidth, table.Column{Header: "Public IP"})
	columns = appendIf(columns, width >= wansQualityWidth,
		table.Column{Header: "Latency", Align: table.Right},
		table.Column{Header: "Loss", Align: table.Right},
		table.Column{Header: "Avail", Align: table.Right})
	columns = appendIf(columns, width >= wansRatesWidth,
		table.Column{Header: "Down", Align: table.Right},
		table.Column{Header: "Up", Align: table.Right})

	rows := make([][]table.Cell, 0, len(snapshot.Stats.WANs))
	for _, wan := range snapshot.Stats.WANs {
		rows = append(rows, wanRow(widgetTheme.Glyphs, wan, width))
	}

	return table.New(widgetTheme,
		table.WithColumns(columns...),
		table.WithRows(rows...),
		table.WithEmptyMessage("The gateway reports no internet connection."),
	).Render(width)
}

// wanRow renders one connection with the columns the width allows.
func wanRow(glyphs theme.Glyphs, wan api.WAN, width int) []table.Cell {
	tone, state := theme.ToneInfo, "Standby"

	switch {
	case !wan.Up:
		tone, state = theme.ToneDanger, "Down"
	case wan.Active:
		tone, state = theme.ToneSuccess, "Active"
	}

	cells := []table.Cell{
		table.Toned(marked(glyphs, tone, wan.Name), theme.ToneText),
		table.Toned(state, tone),
		table.Text(wan.ISP),
	}

	if width >= wansAddressWidth {
		cells = append(cells, table.Toned(wan.IP, theme.ToneMuted))
	}

	if width >= wansQualityWidth {
		cells = append(cells,
			table.Toned(milliseconds(wan.LatencyMs), latencyTone(wan.LatencyMs)),
			table.Text(format.Percent(wan.PacketLossPercent)),
			table.Text(fmt.Sprintf("%.2f%%", wan.UptimePercent)),
		)
	}

	if width >= wansRatesWidth {
		cells = append(cells, table.Text(format.Rate(wan.RxRateBps)), table.Text(format.Rate(wan.TxRateBps)))
	}

	return cells
}
