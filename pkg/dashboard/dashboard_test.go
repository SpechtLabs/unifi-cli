package dashboard_test

import (
	"testing"
	"time"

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
