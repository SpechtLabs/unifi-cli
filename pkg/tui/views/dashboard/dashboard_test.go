package dashboard_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard/dashboardtest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	dashboardview "github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard"
)

func TestRenderDefaultDashboard(t *testing.T) {
	t.Parallel()

	snapshot := dashboardtest.Cloud(t)

	for _, width := range []int{160, 120, 80, 50} {
		t.Run(fmt.Sprintf("default-%d", width), func(t *testing.T) {
			t.Parallel()

			rendered := dashboardview.Render(tuitest.Theme(), snapshot, config.DefaultDashboard(), width, 0)

			componenttest.AssertFits(t, rendered, width)
			tuitest.Golden(t, fmt.Sprintf("default-%d", width), rendered)
		})
	}

	t.Run("default-ascii", func(t *testing.T) {
		t.Parallel()

		rendered := dashboardview.Render(tuitest.ASCIITheme(), snapshot, config.DefaultDashboard(), 120, 0)

		componenttest.AssertFits(t, rendered, 120)
		tuitest.Golden(t, "default-ascii", rendered)
	})

	t.Run("default-local", func(t *testing.T) {
		t.Parallel()

		rendered := dashboardview.Render(tuitest.Theme(), dashboardtest.Local(t), config.DefaultDashboard(), 120, 0)

		componenttest.AssertFits(t, rendered, 120)
		tuitest.Golden(t, "default-local", rendered)
	})
}

func TestRenderFillsHeight(t *testing.T) {
	t.Parallel()

	snapshot := dashboardtest.Cloud(t)
	rendered := dashboardview.Render(tuitest.Theme(), snapshot, config.DefaultDashboard(), 160, 60)

	componenttest.AssertFits(t, rendered, 160)
	componenttest.AssertHeight(t, rendered, 60)
	tuitest.Golden(t, "tall-160x60", rendered)
}

func TestRenderCustomLayouts(t *testing.T) {
	t.Parallel()

	snapshot := dashboardtest.Cloud(t)

	cases := []struct {
		name   string
		layout config.Dashboard
		width  int
	}{
		{name: "all-widgets", width: 140, layout: config.Dashboard{Rows: []config.DashboardRow{
			{Widgets: []config.Widget{{Type: "wans", Span: 3}, {Type: "poe", Span: 2}}},
			{Widgets: []config.Widget{{Type: "networks"}, {Type: "wifi-experience"}, {Type: "top-apps"}}},
			{Widgets: []config.Widget{{Type: "ports", Span: 3}, {Type: "text", Span: 2, Title: "On call", Options: map[string]any{"content": "Maintenance window: Sunday 02:00-04:00.\nCore Switch firmware goes first."}}}},
		}}},
		{name: "unknown-widget", width: 120, layout: config.Dashboard{Rows: []config.DashboardRow{
			{Widgets: []config.Widget{{Type: "trafffic", Span: 2}, {Type: "health"}}},
		}}},
		{name: "single-widget", width: 100, layout: dashboardview.Only(config.DefaultDashboard(), []string{"traffic"}, 100)},
		{name: "empty-layout", width: 80, layout: config.Dashboard{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := dashboardview.Render(tuitest.Theme(), snapshot, tc.layout, tc.width, 0)

			componenttest.AssertFits(t, rendered, tc.width)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

// TestRenderDegrades proves the dashboard draws at every width, with no
// data and with every source failing, without overflowing.
func TestRenderDegrades(t *testing.T) {
	t.Parallel()

	full := dashboardtest.Cloud(t)

	failed := dashboard.Snapshot{FetchedAt: full.FetchedAt, Context: "home", Errors: map[dashboard.Part]string{}}
	for _, part := range dashboard.Parts() {
		failed.Errors[part] = "The controller did not answer."
	}

	for name, snapshot := range map[string]dashboard.Snapshot{"full": full, "empty": {}, "failed": failed} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			for _, width := range append(componenttest.Widths(), 30, 59, 60, 99, 100, 240) {
				rendered := dashboardview.Render(tuitest.Theme(), snapshot, config.DefaultDashboard(), width, 0)
				componenttest.AssertFits(t, rendered, width)
			}
		})
	}

	t.Run("failed-golden", func(t *testing.T) {
		t.Parallel()

		tuitest.Golden(t, "failed-120", dashboardview.Render(tuitest.Theme(), failed, config.DefaultDashboard(), 120, 0))
	})
}

func TestGridFocusAndBounds(t *testing.T) {
	t.Parallel()

	snapshot := dashboardtest.Cloud(t)
	layoutConfig := config.DefaultDashboard()

	if count := dashboardview.Count(layoutConfig); count != 10 {
		t.Fatalf("Count = %d, want 10", count)
	}

	plain := dashboardview.Grid(tuitest.Theme(), snapshot, layoutConfig, 120, 0, dashboardview.NoFocus)
	focused := dashboardview.Grid(tuitest.Theme(), snapshot, layoutConfig, 120, 0, 3)

	if strings.Contains(tuitest.Strip(plain), "▸") || !strings.Contains(tuitest.Strip(focused), "─ ▸ Traffic ─") {
		t.Error("the focused widget, and only it, must carry the focus mark, which shows without color")
	}

	if strings.Count(plain, "\n") != strings.Count(focused, "\n") {
		t.Error("focusing a widget changed the height of the grid")
	}

	colorless := tuitest.Strip(dashboardview.Grid(tuitest.ASCIITheme(), snapshot, layoutConfig, 120, 0, 3))
	if !strings.Contains(colorless, "- > Traffic -") {
		t.Error("the ASCII theme does not mark the focused widget")
	}

	if plain == focused {
		t.Error("focusing a widget did not change its styling")
	}

	top, bottom := dashboardview.Bounds(snapshot, layoutConfig, 120, 0, 3)
	lines := strings.Split(tuitest.Strip(plain), "\n")

	if top <= 0 || bottom <= top || bottom > len(lines) {
		t.Fatalf("Bounds = %d, %d with %d lines", top, bottom, len(lines))
	}

	if !strings.Contains(lines[top], "Traffic") {
		t.Errorf("line %d is not the top of the traffic panel: %q", top, lines[top])
	}

	if total := layout.Height(plain); total != len(lines) {
		t.Errorf("height %d does not match %d lines", total, len(lines))
	}
}

func TestCatalog(t *testing.T) {
	t.Parallel()

	rendered := dashboardview.Catalog(tuitest.Theme(), 140)

	componenttest.AssertFits(t, rendered, 140)
	tuitest.Golden(t, "catalog", rendered)

	if entries := dashboardview.CatalogEntries(); len(entries) != len(dashboardview.Widgets()) {
		t.Errorf("the catalog has %d entries for %d widgets", len(entries), len(dashboardview.Widgets()))
	}
}

func TestOnlyWrapsIntoBalancedRows(t *testing.T) {
	t.Parallel()

	types := []string{"wans", "poe", "networks", "wifi-experience", "top-apps", "ports"}

	cases := []struct {
		name  string
		count int
		width int
		want  []int
	}{
		{name: "none", count: 0, width: 120, want: nil},
		{name: "one", count: 1, width: 120, want: []int{1}},
		{name: "three fit 120", count: 3, width: 120, want: []int{3}},
		{name: "four balance into two rows", count: 4, width: 120, want: []int{2, 2}},
		{name: "five", count: 5, width: 120, want: []int{3, 2}},
		{name: "six at 120", count: 6, width: 120, want: []int{3, 3}},
		{name: "six at 160", count: 6, width: 160, want: []int{3, 3}},
		{name: "six at 200", count: 6, width: 200, want: []int{3, 3}},
		{name: "five at 200", count: 5, width: 200, want: []int{5}},
		{name: "medium width pairs", count: 5, width: 80, want: []int{2, 2, 1}},
		{name: "narrow stacks", count: 3, width: 50, want: []int{1, 1, 1}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			only := dashboardview.Only(config.DefaultDashboard(), types[:tc.count], tc.width)

			got := make([]int, 0, len(only.Rows))
			for _, row := range only.Rows {
				got = append(got, len(row.Widgets))
			}

			if fmt.Sprint(got) != fmt.Sprint(append([]int{}, tc.want...)) {
				t.Errorf("rows = %v, want %v", got, tc.want)
			}
		})
	}

	rendered := dashboardview.Render(tuitest.Theme(), dashboardtest.Cloud(t), dashboardview.Only(config.DefaultDashboard(), types, 120), 120, 0)

	componenttest.AssertFits(t, rendered, 120)
	tuitest.Golden(t, "ad-hoc-six-120", rendered)
}

func TestSources(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		types []string
		want  []dashboard.Part
	}{
		{name: "traffic", types: []string{"traffic"}, want: []dashboard.Part{dashboard.PartStats}},
		{name: "devices and events", types: []string{"events", "devices"}, want: []dashboard.Part{dashboard.PartDevices, dashboard.PartEvents}},
		{name: "isp", types: []string{"isp"}, want: []dashboard.Part{dashboard.PartStats, dashboard.PartISP}},
		{name: "text needs nothing", types: []string{"text"}, want: []dashboard.Part{}},
		{name: "unknown types are skipped", types: []string{"nope", "poe"}, want: []dashboard.Part{dashboard.PartDevices}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := dashboardview.Sources(dashboardview.Only(config.Dashboard{}, tc.types, 120))
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("Sources = %v, want %v", got, tc.want)
			}
		})
	}

	if all := dashboardview.Sources(config.DefaultDashboard()); len(all) != 5 {
		t.Errorf("the default dashboard draws from %v, want stats, devices, clients, events and isp", all)
	}
}

// TestASCIIThemeDrawsOnlyASCII guards the ASCII glyph set: the goldens
// rendered with it must not hold a single non-ASCII rune.
func TestASCIIThemeDrawsOnlyASCII(t *testing.T) {
	t.Parallel()

	componenttest.AssertASCIIGoldens(t)
}
