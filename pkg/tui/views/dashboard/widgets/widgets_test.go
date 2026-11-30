package widgets_test

import (
	"strings"
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"

	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard/dashboardtest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widgets"
)

// bodyWidth is the width the widget bodies are pinned at: the inside of a
// panel on a third of a 160-column screen.
const bodyWidth = 48

func TestWidgetBodies(t *testing.T) {
	t.Parallel()

	local := dashboardtest.Local(t)
	cloud := dashboardtest.Cloud(t)

	live := local
	for index := range 40 {
		sample := local.Sample()
		sample.Time = sample.Time.Add(-time.Duration(40-index) * 5 * time.Second)
		sample.DownloadBps = float64(120+((index*37)%90)) * 1_000_000
		sample.UploadBps = float64(10+((index*13)%30)) * 1_000_000
		live.Live = append(live.Live, sample)
	}

	cases := []struct {
		name     string
		widget   string
		snapshot dashboard.Snapshot
		width    int
		height   int
		options  widget.Options
	}{
		{name: "health", widget: "health", snapshot: local},
		{name: "internet", widget: "internet", snapshot: local},
		{name: "isp-gateway", widget: "isp", snapshot: local, height: 7},
		{name: "isp-site-manager", widget: "isp", snapshot: cloud, height: 7},
		{name: "traffic", widget: "traffic", snapshot: local, width: 92},
		{name: "traffic-live", widget: "traffic", snapshot: live, width: 92, options: widget.Options{"range": "live"}},
		{name: "traffic-short", widget: "traffic", snapshot: local, height: 5},
		{name: "clients", widget: "clients", snapshot: local},
		{name: "clients-short", widget: "clients", snapshot: local, height: 4},
		{name: "top-clients", widget: "top-clients", snapshot: local},
		{name: "top-clients-usage", widget: "top-clients", snapshot: local, options: widget.Options{"by": "usage", "limit": 8}},
		{name: "top-aps", widget: "top-aps", snapshot: local},
		{name: "air-view", widget: "air-view", snapshot: local},
		{name: "devices", widget: "devices", snapshot: local, width: 92},
		{name: "devices-wide", widget: "devices", snapshot: local, width: 120},
		{name: "devices-narrow", widget: "devices", snapshot: local, width: 40},
		{name: "events", widget: "events", snapshot: local, width: 92},
		{name: "events-security", widget: "events", snapshot: local, width: 92, options: widget.Options{"category": "security", "limit": 4}},
		{name: "wans", widget: "wans", snapshot: local, width: 92},
		{name: "wans-narrow", widget: "wans", snapshot: local},
		{name: "poe", widget: "poe", snapshot: local},
		{name: "networks", widget: "networks", snapshot: local},
		{name: "wifi-experience", widget: "wifi-experience", snapshot: local},
		{name: "top-apps", widget: "top-apps", snapshot: local},
		{name: "ports", widget: "ports", snapshot: local, width: 76},
		{name: "ports-office", widget: "ports", snapshot: local, options: widget.Options{"device": "Office Switch"}},
		{name: "ports-missing", widget: "ports", snapshot: local, options: widget.Options{"device": "Attic Switch"}},
		{name: "text", widget: "text", snapshot: local, options: widget.Options{"content": "Maintenance window: Sunday 02:00-04:00.\nCore Switch firmware goes first, the access points follow one by one."}},
		{name: "text-empty", widget: "text", snapshot: local},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			implementation, known := widgets.Lookup(tc.widget)
			if !known {
				t.Fatalf("widget %q is not in the catalog", tc.widget)
			}

			width := tc.width
			if width == 0 {
				width = bodyWidth
			}

			height := tc.height
			if height == 0 {
				height = implementation.Height(tc.snapshot, width, tc.options)
			}

			rendered := implementation.Render(tuitest.Theme(), tc.snapshot, width, height, tc.options)

			componenttest.AssertFits(t, rendered, width)

			if lines := layout.Height(rendered); lines > height {
				t.Errorf("the body has %d lines, more than the %d it was given", lines, height)
			}

			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestWidgetBodiesASCII(t *testing.T) {
	t.Parallel()

	snapshot := dashboardtest.Local(t)

	for _, implementation := range widgets.All() {
		t.Run(implementation.Type(), func(t *testing.T) {
			t.Parallel()

			height := implementation.Height(snapshot, bodyWidth, nil)
			rendered := implementation.Render(tuitest.ASCIITheme(), snapshot, bodyWidth, height, nil)

			componenttest.AssertFits(t, rendered, bodyWidth)
			tuitest.Golden(t, "ascii-"+implementation.Type(), rendered)
		})
	}
}

// TestWidgetsDegrade proves that no widget panics or overflows on an empty
// snapshot, on a snapshot whose parts all failed, or at tiny sizes.
func TestWidgetsDegrade(t *testing.T) {
	t.Parallel()

	full := dashboardtest.Local(t)

	failed := dashboard.Snapshot{FetchedAt: full.FetchedAt, Errors: map[dashboard.Part]string{}}
	for _, part := range dashboard.Parts() {
		failed.Errors[part] = "The controller did not answer."
	}

	snapshots := map[string]dashboard.Snapshot{"full": full, "empty": {}, "failed": failed}

	for _, implementation := range widgets.All() {
		for name, snapshot := range snapshots {
			t.Run(implementation.Type()+"/"+name, func(t *testing.T) {
				t.Parallel()

				for _, width := range append(componenttest.Widths(), 20, 30, 200) {
					for _, height := range []int{1, 2, 3, 8, 40} {
						rendered := implementation.Render(tuitest.Theme(), snapshot, width, height, nil)
						componenttest.AssertFits(t, rendered, width)

						_ = implementation.Frame(tuitest.Theme(), snapshot, width, nil)
						_ = implementation.Height(snapshot, width, nil)
					}
				}
			})
		}
	}
}

func TestCatalogIsComplete(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}

	for _, implementation := range widgets.All() {
		if implementation.Type() == "" || implementation.Title() == "" || implementation.Description() == "" {
			t.Errorf("widget %q lacks a type, a title or a description", implementation.Type())
		}

		if seen[implementation.Type()] {
			t.Errorf("widget type %q is listed twice", implementation.Type())
		}

		seen[implementation.Type()] = true

		if found, known := widgets.Lookup(implementation.Type()); !known || found.Type() != implementation.Type() {
			t.Errorf("Lookup(%q) does not find the widget", implementation.Type())
		}
	}

	if _, known := widgets.Lookup("no-such-widget"); known {
		t.Error("Lookup finds a widget that does not exist")
	}
}

func TestHealthNamesAnIdleVPN(t *testing.T) {
	t.Parallel()

	implementation, _ := widgets.Lookup("health")

	cases := []struct {
		name     string
		health   api.SubsystemHealth
		clients  []api.Client
		want     string
		unwanted string
	}{
		{name: "no status and no clients", health: api.SubsystemHealth{Subsystem: "vpn"}, want: "VPN  no tunnels", unwanted: "unknown"},
		{name: "unknown status and no clients", health: api.SubsystemHealth{Subsystem: "vpn", Status: "unknown"}, want: "no tunnels"},
		{name: "ok without clients", health: api.SubsystemHealth{Subsystem: "vpn", Status: "ok"}, want: "healthy"},
		{name: "clients counted from the client list", health: api.SubsystemHealth{Subsystem: "vpn"}, clients: []api.Client{{Type: api.ClientVPN}}, want: "1 client", unwanted: "no tunnels"},
		{name: "failing", health: api.SubsystemHealth{Subsystem: "vpn", Status: "error"}, want: "down"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			snapshot := dashboard.Snapshot{Stats: api.SiteStats{Health: []api.SubsystemHealth{tc.health}}, Clients: tc.clients}
			rendered := tuitest.Strip(implementation.Render(tuitest.Theme(), snapshot, bodyWidth, 1, nil))

			if !strings.Contains(rendered, tc.want) || (tc.unwanted != "" && strings.Contains(rendered, tc.unwanted)) {
				t.Errorf("rendered %q, want %q and not %q", rendered, tc.want, tc.unwanted)
			}
		})
	}
}

func TestEventsNeverShowNegativeAges(t *testing.T) {
	t.Parallel()

	implementation, _ := widgets.Lookup("events")
	now := time.Date(2026, 3, 14, 20, 30, 0, 0, time.UTC)

	snapshot := dashboard.Snapshot{FetchedAt: now, Events: []api.Event{
		{Time: now.Add(3 * time.Hour), Message: "from the future", Severity: api.SeverityInfo},
		{Time: now.Add(-90 * time.Second), Message: "recent", Severity: api.SeverityInfo},
	}}

	rendered := tuitest.Strip(implementation.Render(tuitest.Theme(), snapshot, bodyWidth, 2, nil))
	if !strings.Contains(rendered, "just now  from the future") || strings.Contains(rendered, "-") || !strings.Contains(rendered, "1m ago  recent") {
		t.Errorf("unexpected ages:\n%s", rendered)
	}
}
