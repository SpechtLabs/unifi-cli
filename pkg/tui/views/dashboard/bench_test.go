package dashboard_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard/dashboardtest"
	dashboardview "github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard"
)

// benchModel returns a 200x60 model showing the demo snapshot.
func benchModel(b *testing.B) dashboardview.Model {
	b.Helper()

	snapshot := dashboardtest.Cloud(b)

	var model tea.Model = dashboardview.NewModel(dashboardview.WithSite(snapshot.Site), dashboardview.WithContextName("home"))

	model, _ = model.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	model, _ = model.Update(dashboardview.LoadedMsg{Site: snapshot.Site, Snapshot: snapshot})

	typed, isModel := model.(dashboardview.Model)
	if !isModel {
		b.Fatalf("Update returned %T", model)
	}

	return typed
}

// BenchmarkView measures one frame of the full default dashboard at 200x60
// with unchanged data, as drawn on every key press and tick.
func BenchmarkView(b *testing.B) {
	model := benchModel(b)

	b.ReportAllocs()

	for b.Loop() {
		_ = model.View()
	}
}

// BenchmarkViewAfterRefresh measures the frame after new data arrived,
// when every widget has to be drawn again.
func BenchmarkViewAfterRefresh(b *testing.B) {
	model := benchModel(b)
	snapshot := model.Snapshot()

	b.ReportAllocs()

	var current tea.Model = model

	for b.Loop() {
		snapshot.FetchedAt = snapshot.FetchedAt.Add(1)
		current, _ = current.Update(dashboardview.LoadedMsg{Site: snapshot.Site, Snapshot: snapshot})
		_ = current.View()
	}
}

// BenchmarkRenderOnce measures the one-shot rendering of `--once`.
func BenchmarkRenderOnce(b *testing.B) {
	model := benchModel(b)
	snapshot := model.Snapshot()

	b.ReportAllocs()

	for b.Loop() {
		_ = dashboardview.Render(model.Theme(), snapshot, config.DefaultDashboard(), 200, 0)
	}
}
