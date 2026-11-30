package components

import (
	"fmt"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/gauge"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/keyvalue"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// internet shows the WAN connection traffic currently uses.
type internet struct{}

// The label column of the internet widget: wide enough for "Availability"
// where the panel has room for it next to the rates, else the width of the
// other labels with the gauge labeled "Avail.".
const (
	internetLabelWidth     = 12
	internetLabelNarrow    = 10
	internetWideLabelWidth = 36
)

// The availability percentages below which the gauge turns to warning and danger.
const (
	uptimeWarning = 99.9
	uptimeDanger  = 99
)

func (internet) Type() string { return "internet" }

func (internet) Sources() []dashboard.Part { return []dashboard.Part{dashboard.PartStats} }

func (internet) Title() string              { return "Internet" }
func (internet) Settings() []widget.Setting { return nil }
func (internet) Grows() bool                { return false }
func (internet) Listing() bool              { return false }

func (internet) Description() string {
	return "Active WAN: ISP, public IP, latency, packet loss, availability, last speed test and current throughput"
}

func (internet) Height(_ dashboard.Snapshot, _ int, _ widget.Options) int { return 6 }

func (internet) Frame(widgetTheme theme.Theme, snapshot dashboard.Snapshot, _ int, _ widget.Options) widget.Frame {
	wan, found := snapshot.ActiveWAN()
	if !found {
		return widget.Frame{}
	}

	frame := widget.Frame{
		Subtitle:     marked(widgetTheme.Glyphs, theme.ToneSuccess, "online"),
		SubtitleTone: theme.ToneSuccess,
		Footer:       wan.Name,
	}

	if !wan.Up {
		frame.Subtitle, frame.SubtitleTone = marked(widgetTheme.Glyphs, theme.ToneDanger, "offline"), theme.ToneDanger
	}

	if standby := standbyWANs(snapshot.Stats.WANs, wan); standby > 0 {
		frame.Footer = wan.Name + widgetTheme.Glyphs.Between() + plural(standby, "failover ready", "failovers ready")
	}

	return frame
}

func (internet) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, height int, _ widget.Options) string {
	if failed := failure(widgetTheme, snapshot, width, dashboard.PartStats); failed != "" {
		return failed
	}

	wan, found := snapshot.ActiveWAN()
	if !found {
		return hint(widgetTheme, width, "The gateway reports no internet connection.")
	}

	glyphs := widgetTheme.Glyphs
	labelWidth, availability := internetLabelWidth, "Availability"

	if width < internetWideLabelWidth {
		labelWidth, availability = internetLabelNarrow, "Avail."
	}

	list := keyvalue.New(widgetTheme,
		keyvalue.WithLabelWidth(labelWidth),
		keyvalue.WithPairs(
			keyvalue.Toned("ISP", wan.ISP, theme.TonePrimary),
			keyvalue.Item("Public IP", wan.IP),
			keyvalue.Toned("Latency", milliseconds(wan.LatencyMs)+glyphs.Between()+format.Percent(wan.PacketLossPercent)+" loss", latencyTone(wan.LatencyMs)),
			keyvalue.Item("Speed test", fitRates(glyphs, wan.DownloadMbps*megabit, wan.UploadMbps*megabit, width-labelWidth-labelGap)),
			keyvalue.Item("Throughput", fitRates(glyphs, float64(wan.RxRateBps), float64(wan.TxRateBps), width-labelWidth-labelGap)),
		),
	).Render(width)

	uptime := gauge.New(widgetTheme,
		gauge.WithLabel(availability),
		gauge.WithLabelWidth(labelWidth),
		gauge.WithPercent(wan.UptimePercent),
		gauge.WithLowIsBad(true),
		gauge.WithWarningAt(uptimeWarning),
		gauge.WithDangerAt(uptimeDanger),
		gauge.WithText(fmt.Sprintf("%.2f%%", wan.UptimePercent)),
	).Render(width)

	summary := layout.Rows(0, list, uptime)

	return layout.Rows(1, summary, internetDetails(widgetTheme, snapshot, width, height-layout.Height(summary)-1))
}

// internetDetails fills the lines a zoomed widget has below its summary:
// every connection of the gateway, then the latency history. It returns ""
// when there is no room, as in the widget's place on the dashboard.
func internetDetails(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, room int) string {
	connections := len(snapshot.Stats.WANs) + 1
	if room < connections+1 {
		return ""
	}

	heading := widgetTheme.Heading()
	sections := []string{layout.Rows(0, heading.Render("CONNECTIONS"), wans{}.Render(widgetTheme, snapshot, width, connections, nil))}
	room -= connections + 2

	if _, found := ispData(snapshot); found && room > detailsGraphLines {
		graphHeight := min(room-1, detailsGraphMax)
		sections = append(sections, layout.Rows(0, heading.Render("LATENCY, LAST 24H"), isp{}.Render(widgetTheme, snapshot, width, graphHeight, nil)))
	}

	return layout.Rows(1, sections...)
}

// The least and the most lines the latency graph of a zoomed widget takes.
const (
	detailsGraphLines = 5
	detailsGraphMax   = 16
)

// labelGap is the space between a label and its value in the list.
const labelGap = 2

// fitRates formats a download and an upload rate for a value column of the
// given width without ever cutting into a number or its unit: it first
// tightens the spacing, then drops the upload rate.
func fitRates(glyphs theme.Glyphs, down, up float64, room int) string {
	candidates := []string{
		downUp(glyphs, down, up),
		glyphs.ArrowDown + " " + rate(down) + " " + glyphs.ArrowUp + " " + rate(up),
		glyphs.ArrowDown + rate(down) + " " + glyphs.ArrowUp + rate(up),
		glyphs.ArrowDown + " " + rate(down),
	}

	for _, candidate := range candidates {
		if format.Width(candidate) <= room {
			return candidate
		}
	}

	return rate(down)
}

// standbyWANs counts the connections that are up besides the active one.
func standbyWANs(wans []api.WAN, active api.WAN) int {
	standby := 0

	for _, wan := range wans {
		if wan.Up && wan.Name != active.Name {
			standby++
		}
	}

	return standby
}
