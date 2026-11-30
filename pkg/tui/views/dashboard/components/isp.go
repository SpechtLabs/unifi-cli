package components

import (
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/graph"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// isp shows the connectivity history of the internet uplink.
type isp struct{}

// ispSeries is the chart series the latency graph is colored as.
const ispSeries = 2

// ispHistory is the connectivity history the widget draws, whatever its
// source.
type ispHistory struct {
	source  string
	latency []float64
	loss    float64
	uptime  float64
}

func (isp) Type() string { return "isp" }

func (isp) Sources() []dashboard.Part {
	return []dashboard.Part{dashboard.PartStats, dashboard.PartISP}
}

func (isp) Title() string              { return "ISP" }
func (isp) Settings() []widget.Setting { return nil }
func (isp) Grows() bool                { return true }
func (isp) Listing() bool              { return false }

func (isp) Description() string {
	return "ISP connectivity over 24h: latency graph, uptime and packet loss (Site Manager metrics for cloud accounts)"
}

func (isp) Height(snapshot dashboard.Snapshot, width int, _ widget.Options) int {
	if _, found := ispData(snapshot); !found && !snapshot.Loading(dashboard.PartStats) {
		// Without a history there is only a note to show: do not keep a
		// graph's worth of empty lines for it.
		return max(1, len(format.Wrap(ispMissing(snapshot), width)))
	}

	return ispHeight
}

func (isp) Frame(widgetTheme theme.Theme, snapshot dashboard.Snapshot, _ int, _ widget.Options) widget.Frame {
	history, found := ispData(snapshot)
	if !found {
		return widget.Frame{}
	}

	frame := widget.Frame{Subtitle: history.source + widgetTheme.Glyphs.Between() + "24h"}

	switch {
	case snapshot.Failed(dashboard.PartISP) != "":
		frame.Footer = "Site Manager unavailable"
	case !snapshot.Cloud:
		frame.Footer = "local account: gateway probe only"
	}

	return frame
}

func (isp) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, height int, _ widget.Options) string {
	history, found := ispData(snapshot)
	if !found {
		if failed := failure(widgetTheme, snapshot, width, dashboard.PartStats); failed != "" {
			return failed
		}

		return hint(widgetTheme, width, ispMissing(snapshot))
	}

	summary := facts(widgetTheme, width,
		[2]string{"avg", milliseconds(mean(history.latency))},
		[2]string{"max", milliseconds(peak(history.latency))},
		[2]string{"loss", format.Percent(history.loss)},
		[2]string{"uptime", format.Percent(history.uptime)},
	)

	if height < 3 {
		return summary
	}

	lifted, floor := lift(history.latency)

	plot := graph.New(widgetTheme,
		graph.WithValues(lifted...),
		graph.WithSeries(ispSeries),
		graph.WithAxis(true),
		graph.WithLabelFormatter(func(value float64) string { return milliseconds(value + floor) }),
	).Render(width, height-1)

	return layout.Rows(0, plot, summary)
}

// ispHeight is the number of lines the widget prefers with a history.
const ispHeight = 6

// ispMissing says why there is no connectivity history to show.
func ispMissing(snapshot dashboard.Snapshot) string {
	if !snapshot.Cloud {
		return "ISP metrics are not available for local accounts. Sign in with a UI account (`unifi login`) to see the Site Manager's connectivity history."
	}

	return "The Site Manager reports no ISP metrics for this console yet."
}

// ispData selects the connectivity history: the Site Manager's when the
// snapshot carries it, else the latency the gateway measured itself.
func ispData(snapshot dashboard.Snapshot) (ispHistory, bool) {
	if snapshot.ISP != nil && len(snapshot.ISP.Latency) > 0 {
		return ispHistory{
			source:  "Site Manager",
			latency: values(snapshot.ISP.Latency),
			loss:    mean(values(snapshot.ISP.PacketLoss)),
			uptime:  mean(values(snapshot.ISP.Uptime)),
		}, true
	}

	if len(snapshot.Stats.Latency) == 0 {
		return ispHistory{}, false
	}

	history := ispHistory{source: "gateway", latency: values(snapshot.Stats.Latency)}

	if wan, found := snapshot.ActiveWAN(); found {
		history.loss, history.uptime = wan.PacketLossPercent, wan.UptimePercent
	}

	return history, true
}
