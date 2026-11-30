package widgets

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
		frame.Footer = fmt.Sprintf("%s · %s", wan.Name, plural(standby, "failover ready", "failovers ready"))
	}

	return frame
}

func (internet) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, _ int, _ widget.Options) string {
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
			keyvalue.Toned("Latency", fmt.Sprintf("%s · %s loss", milliseconds(wan.LatencyMs), format.Percent(wan.PacketLossPercent)), latencyTone(wan.LatencyMs)),
			keyvalue.Item("Speed test", downUp(glyphs, wan.DownloadMbps*megabit, wan.UploadMbps*megabit)),
			keyvalue.Item("Throughput", downUp(glyphs, float64(wan.RxRateBps), float64(wan.TxRateBps))),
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

	return layout.Rows(0, list, uptime)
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
