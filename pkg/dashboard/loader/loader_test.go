package loader_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/cache"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
	sitemanagermocks "github.com/spechtlabs/unifi-cli/pkg/client/sitemanager/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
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

			if loadErr != nil && (len(loadErr.Advice()) == 0 || !strings.Contains(loadErr.Error(), "Nothing could be loaded")) {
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

func TestStreamDeliversPartByPart(t *testing.T) {
	t.Parallel()

	clock, at := fixedClock()
	client := unifimocks.NewClient()
	release := make(chan struct{})

	client.EventsFunc = func(ctx context.Context, _ api.Site, _ api.EventQuery) ([]api.Event, humane.Error) {
		select {
		case <-release:
		case <-ctx.Done():
		}

		return []api.Event{{Message: "late"}}, nil
	}

	var (
		mutex    sync.Mutex
		partials []dashboard.Snapshot
	)

	cloud := sitemanagermocks.NewClient()
	console := sitemanagermocks.DefaultISPMetrics()[0].ConsoleID

	snapshot, loadErr := loader.New(client, loader.WithClock(clock), loader.WithSiteManager(cloud), loader.WithConsoleID(console)).
		Stream(t.Context(), unifimocks.DefaultSite(), func(partial dashboard.Snapshot) {
			mutex.Lock()
			defer mutex.Unlock()

			partials = append(partials, partial)

			// Everything but the slow part has arrived: let it finish.
			if len(partial.Pending) == 1 && partial.Pending[dashboard.PartEvents] {
				close(release)
			}
		})
	if loadErr != nil {
		t.Fatalf("Stream failed: %v", loadErr)
	}

	if !snapshot.Complete() || snapshot.Pending != nil || len(snapshot.Events) != 1 || snapshot.ISP == nil {
		t.Errorf("the final snapshot is not complete: pending=%v events=%d", snapshot.Pending, len(snapshot.Events))
	}

	if len(partials) != 5 {
		t.Fatalf("got %d partial snapshots, want one per part but the last", len(partials))
	}

	for index, partial := range partials {
		if want := 5 - index; len(partial.Pending) != want {
			t.Errorf("partial %d has %d pending parts, want %d", index, len(partial.Pending), want)
		}

		if !partial.Loading(dashboard.PartEvents) || len(partial.Events) != 0 || !partial.FetchedAt.Equal(at) {
			t.Errorf("partial %d: the slow part must stay pending and empty: %+v", index, partial.Pending)
		}
	}

	last := partials[len(partials)-1]
	if len(last.Devices) == 0 || len(last.Clients) == 0 || len(last.Stats.WANs) == 0 || last.ISP == nil {
		t.Error("the parts that arrived are missing from the last partial snapshot")
	}
}

func TestStreamReportsFailuresAndThrottling(t *testing.T) {
	t.Parallel()

	limited := humane.Wrap(&transport.StatusError{StatusCode: http.StatusTooManyRequests, Method: "GET", Path: "/stat"}, "The controller is rate limiting requests.", "Wait a minute.")

	cases := []struct {
		name          string
		err           humane.Error
		wantThrottled bool
	}{
		{name: "a plain failure", err: humane.New("The controller did not answer.", "Try again.")},
		{name: "a rate limit", err: limited, wantThrottled: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := unifimocks.NewClient()
			client.StatsFunc = func(context.Context, api.Site) (api.SiteStats, humane.Error) { return api.SiteStats{}, tc.err }

			snapshot, loadErr := loader.New(client).Stream(t.Context(), unifimocks.DefaultSite(), func(dashboard.Snapshot) {})
			if loadErr != nil {
				t.Fatalf("one failing part must not fail the load: %v", loadErr)
			}

			if snapshot.Throttled != tc.wantThrottled || snapshot.State(dashboard.PartStats) != dashboard.PartFailed {
				t.Errorf("throttled=%v state=%q", snapshot.Throttled, snapshot.State(dashboard.PartStats))
			}

			failure := snapshot.Failure(dashboard.PartStats)
			if failure == nil || len(failure.Advice()) == 0 || failure.Error() != snapshot.Failed(dashboard.PartStats) {
				t.Errorf("the failed part must keep its error with the advice next to its text: %v", failure)
			}

			if tc.wantThrottled && failure.Cause() == nil {
				t.Error("the failed part lost its cause chain")
			}

			encoded, encodeErr := json.Marshal(snapshot)
			if encodeErr != nil || strings.Contains(string(encoded), "ailures") {
				t.Errorf("the errors themselves must not be written out: %v %s", encodeErr, encoded)
			}
		})
	}
}

// TestSnapshotHoldsNoSecrets guards the on-disk cache: the cache refuses a
// value with a field named like a secret, so a snapshot must pass its
// guard, and its transient fields must not be stored at all.
func TestSnapshotHoldsNoSecrets(t *testing.T) {
	t.Parallel()

	cloud := sitemanagermocks.NewClient()

	snapshot, loadErr := loader.New(unifimocks.NewClient(), loader.WithSiteManager(cloud), loader.WithConsoleID(sitemanagermocks.DefaultISPMetrics()[0].ConsoleID)).
		Load(t.Context(), unifimocks.DefaultSite())
	if loadErr != nil {
		t.Fatalf("Load failed: %v", loadErr)
	}

	snapshot.Pending = map[dashboard.Part]bool{dashboard.PartEvents: true}
	snapshot.Throttled = true
	snapshot.Live = []dashboard.Sample{{Clients: 1}}

	encoded, guardErr := cache.Guard(snapshot, nil)
	if guardErr != nil {
		t.Fatalf("the cache's guard refuses the snapshot: %v", guardErr)
	}

	fields := map[string]json.RawMessage{}
	if decodeErr := json.Unmarshal(encoded, &fields); decodeErr != nil {
		t.Fatalf("the stored snapshot does not decode: %v", decodeErr)
	}

	for _, want := range []string{"site", "stats", "devices", "clients", "events", "isp", "fetchedAt"} {
		if _, present := fields[want]; !present {
			t.Errorf("the stored snapshot lacks %q", want)
		}
	}

	for _, transient := range []string{"pending", "Pending", "throttled", "Throttled", "live", "Live"} {
		if _, present := fields[transient]; present {
			t.Errorf("the transient field %q is stored", transient)
		}
	}

	restored := dashboard.Snapshot{}
	if decodeErr := json.Unmarshal(encoded, &restored); decodeErr != nil || len(restored.Devices) != len(snapshot.Devices) || !restored.Complete() {
		t.Errorf("a stored snapshot does not come back complete: %v", decodeErr)
	}

	leaky := struct {
		dashboard.Snapshot

		APIKey string `json:"apiKey"`
	}{Snapshot: snapshot, APIKey: "should never be here"}

	if _, leakErr := cache.Guard(leaky, nil); leakErr == nil {
		t.Error("the guard this test relies on does not catch an API key")
	}
}

func TestWithPartsFetchesOnlyThoseParts(t *testing.T) {
	t.Parallel()

	client := unifimocks.NewClient()
	client.EventsFunc = func(context.Context, api.Site, api.EventQuery) ([]api.Event, humane.Error) {
		t.Error("the events were fetched although they were not asked for")

		return nil, nil
	}
	client.InfoFunc = func(context.Context) (api.Info, humane.Error) {
		t.Error("the controller information was fetched although it was not asked for")

		return api.Info{}, nil
	}

	parts := []dashboard.Part{dashboard.PartDevices, dashboard.PartClients, dashboard.PartStats}
	seen := 0

	snapshot, loadErr := loader.New(client, loader.WithParts(parts...), loader.WithSiteManager(sitemanagermocks.NewClient())).
		Stream(t.Context(), unifimocks.DefaultSite(), func(partial dashboard.Snapshot) {
			seen++

			if partial.Loading(dashboard.PartEvents) || partial.Loading(dashboard.PartInfo) || partial.Loading(dashboard.PartISP) {
				t.Errorf("parts that are not fetched are marked as pending: %v", partial.Pending)
			}
		})
	if loadErr != nil {
		t.Fatalf("Stream failed: %v", loadErr)
	}

	if seen != 2 || len(snapshot.Devices) == 0 || len(snapshot.Clients) == 0 || len(snapshot.Stats.WANs) == 0 {
		t.Errorf("the asked parts are missing or arrived in %d steps", seen)
	}

	if len(snapshot.Events) != 0 || snapshot.ISP != nil || len(snapshot.Errors) != 0 || !snapshot.Complete() {
		t.Errorf("parts that were not asked for must stay empty and settled: %+v", snapshot.Errors)
	}

	failing := humane.New("The controller did not answer.", "Try again.")
	client.DevicesFunc = func(context.Context, api.Site) ([]api.Device, humane.Error) { return nil, failing }

	if _, oneErr := loader.New(client, loader.WithParts(dashboard.PartDevices)).Load(t.Context(), unifimocks.DefaultSite()); oneErr == nil || !strings.Contains(oneErr.Error(), "The controller did not answer.") {
		t.Errorf("a load whose only part failed must fail with that part's reason: %v", oneErr)
	}
}
