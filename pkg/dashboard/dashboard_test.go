package dashboard_test

import (
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
)

func TestHistory(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 3, 14, 20, 0, 0, 0, time.UTC)
	sample := func(second int) dashboard.Sample {
		return dashboard.Sample{Time: start.Add(time.Duration(second) * time.Second), Clients: second}
	}

	cases := []struct {
		name    string
		size    int
		seconds []int
		want    []int
	}{
		{name: "empty", size: 3, want: []int{}},
		{name: "partly filled", size: 3, seconds: []int{1, 2}, want: []int{1, 2}},
		{name: "exactly full", size: 3, seconds: []int{1, 2, 3}, want: []int{1, 2, 3}},
		{name: "wraps and drops the oldest", size: 3, seconds: []int{1, 2, 3, 4, 5}, want: []int{3, 4, 5}},
		{name: "ignores replays and older samples", size: 3, seconds: []int{1, 2, 2, 1, 3}, want: []int{1, 2, 3}},
		{name: "default size", size: 0, seconds: []int{1}, want: []int{1}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			history := dashboard.NewHistory(tc.size)
			for _, second := range tc.seconds {
				history.Record(sample(second))
			}

			got := history.Samples()
			if len(got) != len(tc.want) || history.Len() != len(tc.want) {
				t.Fatalf("got %d samples (Len %d), want %d", len(got), history.Len(), len(tc.want))
			}

			for index, want := range tc.want {
				if got[index].Clients != want {
					t.Errorf("sample %d = %d, want %d", index, got[index].Clients, want)
				}
			}

			history.Reset()

			if history.Len() != 0 || len(history.Samples()) != 0 {
				t.Error("Reset leaves samples behind")
			}
		})
	}
}

func TestSnapshotActiveWAN(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		wans      []api.WAN
		want      string
		wantFound bool
	}{
		{name: "none"},
		{name: "the active one", wans: []api.WAN{{Name: "WAN", Up: true}, {Name: "WAN2", Up: true, Active: true}}, want: "WAN2", wantFound: true},
		{name: "the first that is up", wans: []api.WAN{{Name: "WAN"}, {Name: "WAN2", Up: true}}, want: "WAN2", wantFound: true},
		{name: "the first when all are down", wans: []api.WAN{{Name: "WAN"}, {Name: "WAN2"}}, want: "WAN", wantFound: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			wan, found := dashboard.Snapshot{Stats: api.SiteStats{WANs: tc.wans}}.ActiveWAN()
			if found != tc.wantFound || wan.Name != tc.want {
				t.Errorf("ActiveWAN = %q, %v; want %q, %v", wan.Name, found, tc.want, tc.wantFound)
			}
		})
	}
}

func TestSnapshotSample(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 3, 14, 20, 30, 0, 0, time.UTC)
	snapshot := dashboard.Snapshot{
		FetchedAt: at,
		Clients:   []api.Client{{Name: "a"}, {Name: "b"}},
		Stats: api.SiteStats{WANs: []api.WAN{
			{Name: "WAN", Up: true, Active: true, LatencyMs: 4, RxRateBps: 100, TxRateBps: 10},
			{Name: "WAN2", Up: true, LatencyMs: 38, RxRateBps: 5, TxRateBps: 1},
		}},
	}

	sample := snapshot.Sample()
	if !sample.Time.Equal(at) || sample.Clients != 2 || sample.DownloadBps != 105 || sample.UploadBps != 11 || sample.LatencyMs != 4 {
		t.Errorf("unexpected sample: %+v", sample)
	}

	if (dashboard.Snapshot{}).Empty() != true || snapshot.Empty() {
		t.Error("Empty does not follow FetchedAt")
	}

	if snapshot.Failed(dashboard.PartStats) != "" {
		t.Error("a part without an error counts as failed")
	}
}

func TestSnapshotExtract(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 3, 14, 20, 30, 0, 0, time.UTC)
	snapshot := dashboard.Snapshot{
		Context:   "home",
		Site:      api.Site{Name: "Default"},
		FetchedAt: at,
		Devices:   []api.Device{{Name: "Core Switch"}},
		Clients:   []api.Client{},
		Events:    []api.Event{{Message: "hello"}},
		Stats:     api.SiteStats{WANs: []api.WAN{{Name: "WAN"}}},
		Errors:    map[dashboard.Part]string{dashboard.PartClients: "The clients failed.", dashboard.PartEvents: "The events failed."},
	}

	extract := snapshot.Extract([]dashboard.Part{dashboard.PartDevices, dashboard.PartClients})

	if extract.Context != "home" || extract.Site.Name != "Default" || !extract.FetchedAt.Equal(at) {
		t.Errorf("the envelope is incomplete: %+v", extract)
	}

	if extract.Devices == nil || len(*extract.Devices) != 1 || extract.Clients == nil {
		t.Error("the selected parts are missing; an empty selected list must stay present")
	}

	if extract.Events != nil || extract.Stats != nil || extract.Controller != nil || extract.ISP != nil {
		t.Error("parts that were not selected are present")
	}

	if len(extract.Errors) != 1 || extract.Errors[dashboard.PartClients] == "" {
		t.Errorf("errors = %v, want only the selected part's", extract.Errors)
	}

	if bare := snapshot.Extract(nil); bare.Devices != nil || bare.Errors != nil || bare.Site.Name != "Default" {
		t.Errorf("an extract of no parts must be the bare envelope: %+v", bare)
	}
}

func TestSkeletonAndStates(t *testing.T) {
	t.Parallel()

	skeleton := dashboard.Skeleton("home", api.Site{Name: "Default"})

	if !skeleton.Empty() || skeleton.Complete() || skeleton.Context != "home" || skeleton.Devices == nil {
		t.Errorf("unexpected skeleton: %+v", skeleton)
	}

	for _, part := range dashboard.Parts() {
		if skeleton.State(part) != dashboard.PartLoading || !skeleton.Loading(part) {
			t.Errorf("part %q of a skeleton is %q", part, skeleton.State(part))
		}
	}

	if skeleton.Loading(dashboard.PartISP) {
		t.Error("a skeleton cannot know that ISP metrics are on their way")
	}

	settled := dashboard.Snapshot{Errors: map[dashboard.Part]string{dashboard.PartEvents: "The events failed."}}

	cases := []struct {
		part dashboard.Part
		want dashboard.PartState
	}{
		{part: dashboard.PartDevices, want: dashboard.PartLoaded},
		{part: dashboard.PartEvents, want: dashboard.PartFailed},
	}

	for _, tc := range cases {
		if got := settled.State(tc.part); got != tc.want {
			t.Errorf("State(%q) = %q, want %q", tc.part, got, tc.want)
		}
	}

	if !settled.Complete() {
		t.Error("a snapshot without pending parts is not complete")
	}
}

func TestMerge(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 3, 14, 20, 30, 0, 0, time.UTC)
	shown := dashboard.Snapshot{
		Context:   "home",
		FetchedAt: at,
		Devices:   []api.Device{{Name: "old switch"}},
		Clients:   []api.Client{{Name: "old client"}},
		Events:    []api.Event{{Message: "old event"}},
		Errors:    map[dashboard.Part]string{dashboard.PartEvents: "The events failed."},
		Live:      []dashboard.Sample{{Clients: 1}},
	}

	update := dashboard.Snapshot{
		Context:   "home",
		FetchedAt: at.Add(5 * time.Second),
		Devices:   []api.Device{{Name: "new switch"}},
		Pending:   map[dashboard.Part]bool{dashboard.PartClients: true, dashboard.PartEvents: true, dashboard.PartISP: true},
		Throttled: true,
	}

	merged := shown.Merge(update)

	if merged.Devices[0].Name != "new switch" {
		t.Error("a settled part of the update did not replace the shown one")
	}

	if len(merged.Clients) != 1 || merged.Clients[0].Name != "old client" || merged.Loading(dashboard.PartClients) {
		t.Errorf("a pending part must keep the shown data and stay loaded: %+v pending=%v", merged.Clients, merged.Pending)
	}

	if merged.Failed(dashboard.PartEvents) == "" || merged.Loading(dashboard.PartEvents) {
		t.Error("the failure of a part that is being fetched again must stay visible")
	}

	if !merged.Loading(dashboard.PartISP) {
		t.Error("ISP metrics seen for the first time as pending must be shown as loading")
	}

	if !merged.FetchedAt.Equal(update.FetchedAt) || !merged.Throttled || len(merged.Live) != 1 {
		t.Errorf("the envelope must come from the update and the live samples stay: %+v", merged)
	}

	fresh := dashboard.Skeleton("home", api.Site{}).Merge(update)
	if !fresh.Loading(dashboard.PartClients) || fresh.Loading(dashboard.PartDevices) || fresh.Loading(dashboard.PartInfo) {
		t.Errorf("over a skeleton, exactly the update's pending parts stay loading: %v", fresh.Pending)
	}

	final := merged.Merge(dashboard.Snapshot{FetchedAt: at.Add(10 * time.Second), Clients: []api.Client{}, Events: []api.Event{{Message: "new event"}}})
	if !final.Complete() || len(final.Errors) != 0 || len(final.Clients) != 0 || final.Events[0].Message != "new event" {
		t.Errorf("a complete update must replace everything: %+v", final)
	}
}

func TestBackoff(t *testing.T) {
	t.Parallel()

	var backoff dashboard.Backoff

	wants := []time.Duration{10 * time.Second, 20 * time.Second, 40 * time.Second, 80 * time.Second, 160 * time.Second, dashboard.MaxBackoff, dashboard.MaxBackoff}
	for round, want := range wants {
		if got := backoff.Throttled(5 * time.Second); got != want {
			t.Errorf("round %d: wait = %v, want %v", round, got, want)
		}
	}

	backoff.Reset()

	if got := backoff.Throttled(5 * time.Second); got != 10*time.Second {
		t.Errorf("after a reset the wait is %v, want 10s", got)
	}
}

func TestClientsOf(t *testing.T) {
	t.Parallel()

	clients := []api.Client{
		{Name: "phone", UplinkDeviceMAC: "AA:BB:CC:00:00:01"},
		{Name: "laptop", UplinkDeviceMAC: "aa:bb:cc:00:00:01 "},
		{Name: "nas", UplinkDeviceMAC: "aa:bb:cc:00:00:02"},
		{Name: "vpn"},
	}

	cases := []struct {
		name     string
		snapshot dashboard.Snapshot
	}{
		{name: "never indexed", snapshot: dashboard.Snapshot{Clients: clients}},
		{name: "indexed", snapshot: dashboard.Snapshot{Clients: clients}.Indexed()},
		{name: "merged", snapshot: dashboard.Snapshot{}.Merge(dashboard.Snapshot{Clients: clients})},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			for range 2 {
				first := tc.snapshot.ClientsOf("aa:bb:cc:00:00:01")
				if len(first) != 2 || first[0].Name != "phone" || first[1].Name != "laptop" {
					t.Errorf("ClientsOf ignores case or order: %+v", first)
				}

				if second := tc.snapshot.ClientsOf(" AA:BB:CC:00:00:02"); len(second) != 1 || second[0].Name != "nas" {
					t.Errorf("ClientsOf(second device) = %+v", second)
				}

				if none := tc.snapshot.ClientsOf(""); len(none) != 0 {
					t.Errorf("clients without an uplink were attached to the empty address: %+v", none)
				}
			}
		})
	}

	indexed := dashboard.Snapshot{Clients: clients}.Indexed()
	_ = indexed.ClientsOf("aa:bb:cc:00:00:02")

	copied := indexed
	copied.Clients = clients[:1]

	if stale := copied.ClientsOf("aa:bb:cc:00:00:02"); len(stale) != 1 {
		t.Fatalf("a copy shares the lookup until it is indexed again, got %d clients", len(stale))
	}

	if fresh := copied.Indexed().ClientsOf("aa:bb:cc:00:00:02"); len(fresh) != 0 {
		t.Errorf("Indexed did not forget the lookup of the old data: %+v", fresh)
	}
}

func TestSnapshotFailure(t *testing.T) {
	t.Parallel()

	full := humane.New("The controller rejected the API key.", "Run `unifi login` to store a valid API key.")

	snapshot := dashboard.Snapshot{
		Errors:   map[dashboard.Part]string{dashboard.PartStats: full.Error(), dashboard.PartEvents: "The events failed."},
		Failures: map[dashboard.Part]humane.Error{dashboard.PartStats: full},
	}

	if got := snapshot.Failure(dashboard.PartStats); got == nil || len(got.Advice()) != 1 {
		t.Errorf("the failure lost its advice: %v", got)
	}

	if got := snapshot.Failure(dashboard.PartEvents); got == nil || got.Error() != "The events failed." || len(got.Advice()) == 0 {
		t.Errorf("a failure known only by its text must come back as that text, with advice: %v", got)
	}

	if got := snapshot.Failure(dashboard.PartDevices); got != nil {
		t.Errorf("a part that did not fail has the failure %v", got)
	}

	merged := dashboard.Snapshot{}.Merge(snapshot)
	if got := merged.Failure(dashboard.PartStats); got == nil || len(got.Advice()) != 1 {
		t.Errorf("Merge lost the advice of a failed part: %v", got)
	}
}
