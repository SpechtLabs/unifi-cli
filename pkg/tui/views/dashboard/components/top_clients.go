package components

import (
	"cmp"
	"slices"
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/barchart"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// topClients ranks the clients by traffic.
type topClients struct{}

// The values of the "by" option.
const (
	byRate  = "rate"
	byUsage = "usage"
)

// defaultTopLimit is the number of entries the top-N widgets show unless
// their optionLimit option says otherwise.
const defaultTopLimit = 5

func (topClients) Type() string { return "top-clients" }

func (topClients) Sources() []dashboard.Part { return []dashboard.Part{dashboard.PartClients} }

func (topClients) Title() string { return "Top Clients" }
func (topClients) Grows() bool   { return false }
func (topClients) Listing() bool { return true }

func (topClients) Description() string {
	return "Clients ranked by current throughput or by total usage"
}

func (topClients) Settings() []widget.Setting {
	return []widget.Setting{
		{Name: optionLimit, Description: "number of clients shown", Default: "5"},
		{Name: "by", Description: "rate ranks by current throughput, usage by total traffic", Default: byRate},
	}
}

func (topClients) Height(snapshot dashboard.Snapshot, _ int, options widget.Options) int {
	return clampLimit(options.Int(optionLimit, defaultTopLimit), len(rankClients(snapshot.Clients, options)))
}

func (topClients) Frame(_ theme.Theme, _ dashboard.Snapshot, _ int, options widget.Options) widget.Frame {
	if options.String("by", byRate) == byUsage {
		return widget.Frame{Subtitle: "by usage"}
	}

	return widget.Frame{Subtitle: "by rate"}
}

func (topClients) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, height int, options widget.Options) string {
	if failed := failure(widgetTheme, snapshot, width, dashboard.PartClients); failed != "" {
		return failed
	}

	usage := options.String("by", byRate) == byUsage
	ranked := rankClients(snapshot.Clients, options)
	bars := make([]barchart.Bar, 0, len(ranked))

	for _, client := range ranked {
		text := format.Rate(client.TxRateBps + client.RxRateBps)
		if usage {
			text = format.Bytes(client.TxBytes + client.RxBytes)
		}

		bars = append(bars, barchart.Bar{Label: client.Name, Value: clientWeight(client, usage), Text: text})
	}

	return barchart.New(widgetTheme,
		barchart.WithBars(bars...),
		barchart.WithLimit(min(height, clampLimit(options.Int(optionLimit, defaultTopLimit), len(bars)))),
		barchart.WithEmptyMessage("No client is moving traffic right now."),
	).Render(width)
}

// clientWeight is the value a client is ranked by.
func clientWeight(client api.Client, usage bool) float64 {
	if usage {
		return float64(client.TxBytes + client.RxBytes)
	}

	return float64(client.TxRateBps + client.RxRateBps)
}

// rankClients returns the clients with traffic, heaviest first.
func rankClients(connected []api.Client, options widget.Options) []api.Client {
	usage := options.String("by", byRate) == byUsage
	ranked := make([]api.Client, 0, len(connected))

	for _, client := range connected {
		if clientWeight(client, usage) > 0 {
			ranked = append(ranked, client)
		}
	}

	slices.SortStableFunc(ranked, func(left, right api.Client) int {
		return cmp.Or(
			cmp.Compare(clientWeight(right, usage), clientWeight(left, usage)),
			strings.Compare(left.Name, right.Name),
		)
	})

	return ranked
}
