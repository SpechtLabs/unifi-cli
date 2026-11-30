package components

import (
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/barchart"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
)

// topApps ranks the applications by traffic.
type topApps struct{}

func (topApps) Type() string { return "top-apps" }

func (topApps) Sources() []dashboard.Part { return []dashboard.Part{dashboard.PartStats} }

func (topApps) Title() string { return "Top Applications" }
func (topApps) Grows() bool   { return false }
func (topApps) Listing() bool { return true }

func (topApps) Description() string {
	return "Applications ranked by traffic, as identified by the gateway's traffic inspection"
}

func (topApps) Settings() []widget.Setting {
	return []widget.Setting{{Name: optionLimit, Description: "number of applications shown", Default: "5"}}
}

func (topApps) Height(snapshot dashboard.Snapshot, _ int, options widget.Options) int {
	return clampLimit(options.Int(optionLimit, defaultTopLimit), len(snapshot.Stats.TopApplications))
}

func (topApps) Frame(_ theme.Theme, snapshot dashboard.Snapshot, _ int, _ widget.Options) widget.Frame {
	total := int64(0)
	for _, usage := range snapshot.Stats.TopApplications {
		total += usage.Bytes
	}

	if total == 0 {
		return widget.Frame{}
	}

	return widget.Frame{Subtitle: "by usage", Footer: format.Bytes(total) + " total"}
}

func (topApps) Render(widgetTheme theme.Theme, snapshot dashboard.Snapshot, width, height int, options widget.Options) string {
	if failed := failure(widgetTheme, snapshot, width, dashboard.PartStats); failed != "" {
		return failed
	}

	bars := make([]barchart.Bar, 0, len(snapshot.Stats.TopApplications))
	for _, usage := range snapshot.Stats.TopApplications {
		bars = append(bars, barchart.Bar{Label: usage.Name, Value: float64(usage.Bytes), Text: format.Bytes(usage.Bytes)})
	}

	return barchart.New(widgetTheme,
		barchart.WithBars(bars...),
		barchart.WithSeriesColors(true),
		barchart.WithLimit(min(height, clampLimit(options.Int(optionLimit, defaultTopLimit), len(bars)))),
		barchart.WithEmptyMessage("Traffic identification reports no applications."),
	).Render(width)
}
