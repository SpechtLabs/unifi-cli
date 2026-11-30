package components

import (
	"fmt"
	"math"
	"strconv"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/barchart"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/graph"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// clients shows the number of connected clients over time and how they
// connect.
type clients struct{}

// clientSeries is the chart series the client graph is colored as.
const clientSeries = 3

// clientGraphMinHeight is the least number of lines the graph is drawn at;
// below it only the breakdown is shown.
const clientGraphMinHeight = 3

// clientMix is the breakdown of the connected clients.
type clientMix struct {
	wired, wireless, guests, vpn int
}

func (clients) Type() string { return "clients" }

func (clients) Sources() []dashboard.Part {
	return []dashboard.Part{dashboard.PartClients, dashboard.PartStats}
}

func (clients) Title() string              { return "Clients" }
func (clients) Settings() []widget.Setting { return nil }
func (clients) Grows() bool                { return true }
func (clients) Listing() bool              { return false }

func (clients) Description() string {
	return "Connected clients over 24h with the wired, WiFi, guest and VPN breakdown"
}

func (clients) Height(_ dashboard.Snapshot, _ int, _ widget.Options) int { return 10 }

func (clients) Frame(widgetTheme theme.Theme, snapshot dashboard.Snapshot, _ int, _ widget.Options) widget.Frame {
	frame := widget.Frame{Subtitle: fmt.Sprintf("%d online", len(snapshot.Clients)), SubtitleTone: theme.TonePrimary}

	if counts := values(snapshot.Stats.ClientCount); len(counts) > 0 {
		frame.Footer = fmt.Sprintf("24h peak %.0f%savg %.0f", peak(counts), widgetTheme.Glyphs.Between(), mean(counts))
	}

	return frame
}

func (clients) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, height int, _ widget.Options) string {
	if failed := failure(widgetTheme, snapshot, width, dashboard.PartClients); failed != "" {
		return failed
	}

	mix := mixOf(snapshot.Clients)
	bars := []barchart.Bar{
		{Label: "Wired", Value: float64(mix.wired), Text: strconv.Itoa(mix.wired), Tone: theme.TonePrimary},
		{Label: "WiFi", Value: float64(mix.wireless), Text: strconv.Itoa(mix.wireless), Tone: theme.ToneSecondary},
		{Label: "Guests", Value: float64(mix.guests), Text: strconv.Itoa(mix.guests), Tone: theme.ToneInfo},
	}

	if mix.vpn > 0 {
		bars = append(bars, barchart.Bar{Label: wordVPN, Value: float64(mix.vpn), Text: strconv.Itoa(mix.vpn), Tone: theme.ToneWarning})
	}

	breakdown := barchart.New(widgetTheme,
		barchart.WithBars(bars...),
		barchart.WithMax(float64(max(1, len(snapshot.Clients)))),
	).Render(width)

	counts := values(snapshot.Stats.ClientCount)
	graphHeight := height - len(bars) - 1

	if len(counts) == 0 || graphHeight < clientGraphMinHeight {
		return breakdown
	}

	lifted, floor := lift(counts)

	history := graph.New(widgetTheme,
		graph.WithValues(lifted...),
		graph.WithSeries(clientSeries),
		graph.WithAxis(true),
		graph.WithLabelFormatter(func(value float64) string { return strconv.Itoa(int(math.Round(value + floor))) }),
	).Render(width, graphHeight)

	return layout.Rows(1, history, breakdown)
}

// mixOf counts the clients by how they connect. Guests are counted on
// their own, whatever their medium.
func mixOf(connected []api.Client) clientMix {
	mix := clientMix{}

	for _, client := range connected {
		switch {
		case client.Guest:
			mix.guests++
		case client.Type == api.ClientWired:
			mix.wired++
		case client.Type == api.ClientWireless:
			mix.wireless++
		case client.Type == api.ClientVPN:
			mix.vpn++
		}
	}

	return mix
}
