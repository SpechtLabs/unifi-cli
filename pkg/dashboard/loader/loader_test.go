package loader_test

import (
	"context"
	"strings"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
	sitemanagermocks "github.com/spechtlabs/unifi-cli/pkg/client/sitemanager/mocks"
	unifimocks "github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard/loader"
	dashboardmocks "github.com/spechtlabs/unifi-cli/pkg/dashboard/mocks"
)

// fixedClock returns a clock that always tells the same time.
func fixedClock() (func() time.Time, time.Time) {
	at := time.Date(2026, 3, 14, 20, 30, 0, 0, time.UTC)

	return func() time.Time { return at }, at
}

func TestLoadGathersEveryPart(t *testing.T) {
	t.Parallel()

	clock, at := fixedClock()
	client := unifimocks.NewClient()
	site := unifimocks.DefaultSite()

	snapshot, loadErr := loader.New(client, loader.WithClock(clock), loader.WithContextName("home")).Load(t.Context(), site)
	if loadErr != nil {
		t.Fatalf("Load failed: %v", loadErr)
	}

	if snapshot.Context != "home" || snapshot.Site.Name != site.Name || !snapshot.FetchedAt.Equal(at) || snapshot.Cloud || snapshot.ISP != nil {
		t.Errorf("unexpected identity: context=%q site=%q at=%v cloud=%v", snapshot.Context, snapshot.Site.Name, snapshot.FetchedAt, snapshot.Cloud)
	}

	if len(snapshot.Devices) == 0 || len(snapshot.Clients) == 0 || len(snapshot.Events) == 0 || len(snapshot.Stats.WANs) == 0 {
		t.Errorf("the snapshot lacks data: %d devices, %d clients, %d events, %d wans",
			len(snapshot.Devices), len(snapshot.Clients), len(snapshot.Events), len(snapshot.Stats.WANs))
	}

	if len(snapshot.Errors) != 0 {
		t.Errorf("unexpected part errors: %v", snapshot.Errors)
	}
}

func TestLoadDegradesPerPart(t *testing.T) {
	t.Parallel()

	failing := humane.New("The controller did not answer.", "Try again.")

	cases := []struct {
		name       string
		arrange    func(client *unifimocks.Client)
		wantFailed []dashboard.Part
		wantErr    bool
	}{
		{
			name: "one failing source degrades one part",
			arrange: func(client *unifimocks.Client) {
				client.EventsFunc = func(context.Context, api.Site, api.EventQuery) ([]api.Event, humane.Error) { return nil, failing }
			},
			wantFailed: []dashboard.Part{dashboard.PartEvents},
		},
		{
			name: "two failing sources",
			arrange: func(client *unifimocks.Client) {
				client.StatsFunc = func(context.Context, api.Site) (api.SiteStats, humane.Error) { return api.SiteStats{}, failing }
				client.ClientsFunc = func(context.Context, api.Site) ([]api.Client, humane.Error) { return nil, failing }
			},
			wantFailed: []dashboard.Part{dashboard.PartStats, dashboard.PartClients},
		},
		{
			name: "everything failing fails the load",
			arrange: func(client *unifimocks.Client) {
				client.InfoFunc = func(context.Context) (api.Info, humane.Error) { return api.Info{}, failing }
				client.StatsFunc = func(context.Context, api.Site) (api.SiteStats, humane.Error) { return api.SiteStats{}, failing }
				client.DevicesFunc = func(context.Context, api.Site) ([]api.Device, humane.Error) { return nil, failing }
				client.ClientsFunc = func(context.Context, api.Site) ([]api.Client, humane.Error) { return nil, failing }
				client.EventsFunc = func(context.Context, api.Site, api.EventQuery) ([]api.Event, humane.Error) { return nil, failing }
			},
			wantFailed: dashboard.Parts(),
			wantErr:    true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := unifimocks.NewClient()
			tc.arrange(client)

			snapshot, loadErr := loader.New(client).Load(t.Context(), unifimocks.DefaultSite())

			if (loadErr != nil) != tc.wantErr {
				t.Fatalf("Load error = %v, want error %v", loadErr, tc.wantErr)
			}

			if loadErr != nil && (len(loadErr.Advice()) == 0 || !strings.Contains(loadErr.Error(), "could not load anything")) {
				t.Errorf("the error lacks its message or advice: %v", loadErr)
			}

			if len(snapshot.Errors) != len(tc.wantFailed) {
				t.Fatalf("failed parts = %v, want %v", snapshot.Errors, tc.wantFailed)
			}

			for _, part := range tc.wantFailed {
				if snapshot.Failed(part) != failing.Error() {
					t.Errorf("part %q: failure = %q", part, snapshot.Failed(part))
				}
			}

			if snapshot.Devices == nil || snapshot.Clients == nil || snapshot.Events == nil {
				t.Error("failed parts must stay empty lists, not nil, so JSON output keeps its shape")
			}
		})
	}
}

func TestLoadISPMetrics(t *testing.T) {
	t.Parallel()

	metrics := []sitemanager.ISPMetrics{
		{ConsoleID: "other", SiteID: "x", Latency: []api.Point{{Value: 99}}},
		{ConsoleID: "mine", SiteID: "elsewhere", Latency: []api.Point{{Value: 20}}},
		{ConsoleID: "mine", SiteID: unifimocks.DefaultSite().ID, Latency: []api.Point{{Value: 7}}},
	}

	cases := []struct {
		name        string
		consoleID   string
		metrics     []sitemanager.ISPMetrics
		metricsErr  humane.Error
		wantLatency float64
		wantFailed  bool
	}{
		{name: "the entry of the console and site", consoleID: "mine", metrics: metrics, wantLatency: 7},
		{name: "the console's first entry without a site match", consoleID: "mine", metrics: metrics[:2], wantLatency: 20},
		{name: "no entry for the console", consoleID: "absent", metrics: metrics, wantFailed: true},
		{name: "the Site Manager fails", consoleID: "mine", metricsErr: humane.New("The Site Manager is down.", "Wait."), wantFailed: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cloud := sitemanagermocks.NewClient()
			cloud.ISPMetricsFunc = func(context.Context) ([]sitemanager.ISPMetrics, humane.Error) { return tc.metrics, tc.metricsErr }

			snapshot, loadErr := loader.New(unifimocks.NewClient(), loader.WithSiteManager(cloud), loader.WithConsoleID(tc.consoleID)).
				Load(t.Context(), unifimocks.DefaultSite())
			if loadErr != nil {
				t.Fatalf("a failing Site Manager must not fail the load: %v", loadErr)
			}

			if !snapshot.Cloud {
				t.Error("a snapshot loaded with a Site Manager is not marked as cloud")
			}

			if tc.wantFailed {
				if snapshot.ISP != nil || snapshot.Failed(dashboard.PartISP) == "" {
					t.Errorf("want a failed ISP part, got isp=%v errors=%v", snapshot.ISP, snapshot.Errors)
				}

				return
			}

			if snapshot.ISP == nil || snapshot.ISP.Latency[0].Value != tc.wantLatency {
				t.Errorf("selected the wrong ISP metrics: %+v", snapshot.ISP)
			}
		})
	}
}

func TestLoadWithoutClient(t *testing.T) {
	t.Parallel()

	_, loadErr := loader.New(nil).Load(t.Context(), api.Site{})
	if loadErr == nil || len(loadErr.Advice()) == 0 {
		t.Fatalf("want an error with advice, got %v", loadErr)
	}
}

func TestLoadIsBoundedByItsTimeout(t *testing.T) {
	t.Parallel()

	client := unifimocks.NewClient()
	client.StatsFunc = func(ctx context.Context, _ api.Site) (api.SiteStats, humane.Error) {
		<-ctx.Done()

		return api.SiteStats{}, humane.New("The request timed out.", "Try again.")
	}

	started := time.Now()

	snapshot, loadErr := loader.New(client, loader.WithTimeout(20*time.Millisecond)).Load(t.Context(), unifimocks.DefaultSite())
	if loadErr != nil {
		t.Fatalf("Load failed: %v", loadErr)
	}

	if snapshot.Failed(dashboard.PartStats) == "" || time.Since(started) > 5*time.Second {
		t.Errorf("the slow part was not cut off: errors=%v after %v", snapshot.Errors, time.Since(started))
	}
}

func TestMockLoader(t *testing.T) {
	t.Parallel()

	mock := dashboardmocks.NewLoader(dashboard.Snapshot{Context: "home"})

	snapshot, loadErr := mock.Load(t.Context(), api.Site{Name: "Lake House"})
	if loadErr != nil || snapshot.Context != "home" || snapshot.Site.Name != "Lake House" {
		t.Errorf("unexpected answer: %+v, %v", snapshot, loadErr)
	}

	mock.LoadFunc = func(context.Context, api.Site) (dashboard.Snapshot, humane.Error) {
		return dashboard.Snapshot{}, humane.New("The load failed.", "Try again.")
	}

	if _, failErr := mock.Load(t.Context(), api.Site{Name: "Default"}); failErr == nil {
		t.Error("LoadFunc is not used")
	}

	if calls := mock.Calls(); len(calls) != 2 || calls[0].Name != "Lake House" || calls[1].Name != "Default" {
		t.Errorf("unexpected calls: %+v", calls)
	}
}
