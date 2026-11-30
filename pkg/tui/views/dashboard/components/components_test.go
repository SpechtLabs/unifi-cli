package components_test

import (
	"strings"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"

	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard/dashboardtest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/components"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/dashboard/widget"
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

			implementation, known := components.Lookup(tc.widget)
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

	for _, implementation := range components.All() {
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

	for _, implementation := range components.All() {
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

	for _, implementation := range components.All() {
		if implementation.Type() == "" || implementation.Title() == "" || implementation.Description() == "" {
			t.Errorf("widget %q lacks a type, a title or a description", implementation.Type())
		}

		if seen[implementation.Type()] {
			t.Errorf("widget type %q is listed twice", implementation.Type())
		}

		seen[implementation.Type()] = true

		if found, known := components.Lookup(implementation.Type()); !known || found.Type() != implementation.Type() {
			t.Errorf("Lookup(%q) does not find the widget", implementation.Type())
		}
	}

	if _, known := components.Lookup("no-such-widget"); known {
		t.Error("Lookup finds a widget that does not exist")
	}
}

func TestHealthNamesAnIdleVPN(t *testing.T) {
	t.Parallel()

	implementation, _ := components.Lookup("health")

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

	implementation, _ := components.Lookup("events")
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

func TestFailedPanelsSayWhatToDo(t *testing.T) {
	t.Parallel()

	problem := humane.New("The controller rejected the API key.", "Run `unifi login` to store a valid API key.", "Check that the key has not expired.")

	snapshot := dashboard.Snapshot{
		FetchedAt: time.Date(2026, 3, 14, 20, 30, 0, 0, time.UTC),
		Errors:    map[dashboard.Part]string{dashboard.PartDevices: problem.Error(), dashboard.PartEvents: "The events timed out."},
		Failures:  map[dashboard.Part]humane.Error{dashboard.PartDevices: problem},
	}

	devices, _ := components.Lookup("devices")
	rendered := tuitest.Strip(devices.Render(tuitest.Theme(), snapshot, 60, 8, nil))

	for _, want := range []string{"The devices could not be loaded.", "The controller rejected the API key.", "Run `unifi login` to store a valid API key."} {
		if !strings.Contains(rendered, want) {
			t.Errorf("the failed panel lacks %q:\n%s", want, rendered)
		}
	}

	if strings.Contains(rendered, "has not expired") {
		t.Errorf("only the first advice belongs into a panel:\n%s", rendered)
	}

	tuitest.Golden(t, "devices-failed", devices.Render(tuitest.Theme(), snapshot, 60, 8, nil))

	events, _ := components.Lookup("events")
	if text := tuitest.Strip(events.Render(tuitest.Theme(), snapshot, 60, 8, nil)); !strings.Contains(text, "The events timed out.") {
		t.Errorf("a failure known only by its text is not shown:\n%s", text)
	}
}

func TestTopAPsReadExperienceFromTheirClients(t *testing.T) {
	t.Parallel()

	snapshot := dashboard.Snapshot{
		Devices: []api.Device{
			{Name: "AP One", Type: api.DeviceAccessPoint, State: api.DeviceOnline, MAC: "AA:AA:AA:00:00:01", Clients: 2, Radios: []api.Radio{{Satisfaction: 10}}},
			{Name: "AP Two", Type: api.DeviceAccessPoint, State: api.DeviceOnline, MAC: "aa:aa:aa:00:00:02", Clients: 1, Radios: []api.Radio{{Satisfaction: 70}}},
		},
		Clients: []api.Client{
			{Name: "a", UplinkDeviceMAC: "aa:aa:aa:00:00:01", Experience: 90},
			{Name: "b", UplinkDeviceMAC: "AA:AA:AA:00:00:01", Experience: 80},
			{Name: "c", UplinkDeviceMAC: "aa:aa:aa:00:00:02"},
		},
	}.Indexed()

	implementation, _ := components.Lookup("top-aps")
	rendered := tuitest.Strip(implementation.Render(tuitest.Theme(), snapshot, bodyWidth, 2, nil))

	if !strings.Contains(rendered, "2 · 85%") {
		t.Errorf("the experience of AP One must be the average of its clients, whatever the case of the address:\n%s", rendered)
	}

	if !strings.Contains(rendered, "1 · 70%") {
		t.Errorf("an AP whose clients report no experience must fall back to its radios:\n%s", rendered)
	}
}

// TestASCIIThemeDrawsOnlyASCII guards the ASCII glyph set: the goldens
// rendered with it must not hold a single non-ASCII rune.
func TestASCIIThemeDrawsOnlyASCII(t *testing.T) {
	t.Parallel()

	componenttest.AssertASCIIGoldens(t)
}

func TestInternetNeverCutsARate(t *testing.T) {
	t.Parallel()

	snapshot := dashboard.Snapshot{Stats: api.SiteStats{WANs: []api.WAN{{
		Name: "WAN", ISP: "Nordlicht Fiber", IP: "203.0.113.42", Up: true, Active: true,
		DownloadMbps: 942.6, UploadMbps: 37.8, RxRateBps: 169_808_000, TxRateBps: 28_209_000, UptimePercent: 99.98,
	}}}}

	implementation, _ := components.Lookup("internet")

	for width := 60; width >= 22; width-- {
		rendered := tuitest.Strip(implementation.Render(tuitest.Theme(), snapshot, width, 6, nil))

		for line := range strings.SplitSeq(rendered, "\n") {
			if !strings.HasPrefix(line, "Speed test") && !strings.HasPrefix(line, "Throughput") {
				continue
			}

			if strings.Contains(line, "…") {
				t.Errorf("at width %d a rate is cut: %q", width, line)
			}

			if !strings.Contains(line, "↓") || !strings.Contains(line, "bps") {
				t.Errorf("at width %d the download rate is gone: %q", width, line)
			}
		}

		componenttest.AssertFits(t, rendered, width)
	}

	tuitest.Golden(t, "internet-tight", implementation.Render(tuitest.Theme(), snapshot, 33, 6, nil))
}

func TestISPTakesNoRoomItCannotFill(t *testing.T) {
	t.Parallel()

	implementation, _ := components.Lookup("isp")
	full := dashboardtest.Local(t)

	if height := implementation.Height(full, 76, nil); height != 6 {
		t.Errorf("with a latency history the widget prefers %d lines, want 6", height)
	}

	bare := full
	bare.Stats.Latency = nil

	height := implementation.Height(bare, 76, nil)
	rendered := tuitest.Strip(implementation.Render(tuitest.Theme(), bare, 76, height, nil))

	if height > 3 || !strings.Contains(rendered, "not available for local accounts") || strings.Count(rendered, "\n")+1 != height {
		t.Errorf("without a history the widget must be as tall as its note (%d lines):\n%s", height, rendered)
	}

	if loading := implementation.Height(dashboard.Skeleton("home", full.Site), 76, nil); loading < 6 {
		t.Errorf("while loading the widget must keep its place, got %d lines", loading)
	}
}

func TestEventsOffsetAndAbsoluteTime(t *testing.T) {
	t.Parallel()

	implementation, _ := components.Lookup("events")
	snapshot := dashboardtest.Local(t)

	cases := []struct {
		name    string
		options widget.Options
		first   int
		stamp   bool
	}{
		{name: "from the top", options: nil, first: 0},
		{name: "offset", options: widget.Options{"offset": 5}, first: 5},
		{name: "offset past the end stops at the last", options: widget.Options{"offset": 500}, first: len(snapshot.Events) - 1},
		{name: "negative offset", options: widget.Options{"offset": -3}, first: 0},
		{name: "absolute", options: widget.Options{"time": "absolute"}, first: 0, stamp: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := tuitest.Strip(implementation.Render(tuitest.Theme(), snapshot, 100, 3, tc.options))
			firstLine, _, _ := strings.Cut(rendered, "\n")
			event := snapshot.Events[tc.first]

			if !strings.Contains(firstLine, event.Message[:25]) {
				t.Errorf("the first line is not event %d: %q", tc.first, firstLine)
			}

			if stamped := strings.Contains(firstLine, event.Time.Format("2006-01-02 15:04:05")); stamped != tc.stamp {
				t.Errorf("absolute time shown = %v, want %v: %q", stamped, tc.stamp, firstLine)
			}
		})
	}
}

func TestDeviceMetersNeverShowAnEmptyBarForALoad(t *testing.T) {
	t.Parallel()

	snapshot := dashboard.Snapshot{Devices: []api.Device{
		{Name: "light", Type: api.DeviceSwitch, State: api.DeviceOnline, CPUPercent: 9.6, MemoryPercent: 0.4},
		{Name: "idle", Type: api.DeviceSwitch, State: api.DeviceOnline},
		{Name: "busy", Type: api.DeviceSwitch, State: api.DeviceOnline, CPUPercent: 100, MemoryPercent: 62},
	}}

	implementation, _ := components.Lookup("devices")
	lines := strings.Split(tuitest.Strip(implementation.Render(tuitest.Theme(), snapshot, 92, 4, nil)), "\n")

	cases := []struct {
		device string
		want   []string
	}{
		{device: "light", want: []string{"█░░░░ 9.6%", "█░░░░ 0.4%"}},
		{device: "idle", want: []string{"░░░░░   0%"}},
		{device: "busy", want: []string{"█████ 100%", "███░░  62%"}},
	}

	for _, tc := range cases {
		row := ""

		for _, line := range lines {
			if strings.Contains(line, tc.device) {
				row = line
			}
		}

		for _, want := range tc.want {
			if !strings.Contains(row, want) {
				t.Errorf("the row of %q lacks the meter %q: %q", tc.device, want, row)
			}
		}
	}
}
