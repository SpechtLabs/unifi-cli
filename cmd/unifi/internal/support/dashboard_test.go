package support_test

import (
	"context"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	dashboardmocks "github.com/spechtlabs/unifi-cli/pkg/dashboard/mocks"
)

func TestKeepSnapshotStoresOnlyCompleteSnapshots(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 3, 14, 20, 30, 0, 0, time.UTC)

	cases := []struct {
		name      string
		snapshot  dashboard.Snapshot
		wantStore bool
	}{
		{name: "complete", snapshot: dashboard.Snapshot{FetchedAt: at}, wantStore: true},
		{name: "a part failed", snapshot: dashboard.Snapshot{FetchedAt: at, Errors: map[dashboard.Part]string{dashboard.PartStats: "The stats failed."}}},
		{name: "never fetched", snapshot: dashboard.Snapshot{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cache := &dashboardmocks.Cache{}
			support.KeepSnapshot(t.Context(), func(api.Site) dashboard.SnapshotCache { return cache }, tc.snapshot)

			if stored := cache.Stores() == 1; stored != tc.wantStore {
				t.Errorf("stored = %v, want %v", stored, tc.wantStore)
			}
		})
	}

	support.KeepSnapshot(t.Context(), nil, dashboard.Snapshot{FetchedAt: at})
	support.KeepSnapshot(t.Context(), func(api.Site) dashboard.SnapshotCache { return nil }, dashboard.Snapshot{FetchedAt: at})
}

func TestCachedSnapshot(t *testing.T) {
	t.Parallel()

	site := api.Site{ID: "default", Name: "Default"}
	filled := dashboardmocks.NewCache(dashboard.Snapshot{Context: "home"})

	if _, found := support.CachedSnapshot(t.Context(), nil, site); found {
		t.Error("no provider must mean no cached snapshot")
	}

	if _, found := support.CachedSnapshot(t.Context(), func(api.Site) dashboard.SnapshotCache { return nil }, site); found {
		t.Error("no cache must mean no cached snapshot")
	}

	if _, found := support.CachedSnapshot(t.Context(), func(api.Site) dashboard.SnapshotCache { return &dashboardmocks.Cache{} }, site); found {
		t.Error("an empty cache must mean no cached snapshot")
	}

	snapshot, found := support.CachedSnapshot(t.Context(), func(asked api.Site) dashboard.SnapshotCache {
		if asked != site {
			t.Errorf("the cache was opened for %+v", asked)
		}

		return filled
	}, site)
	if !found || snapshot.Context != "home" {
		t.Errorf("the stored snapshot was not returned: %+v, %v", snapshot, found)
	}
}

func TestStreamSnapshotsKeepsWhatItLoaded(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 3, 14, 20, 30, 0, 0, time.UTC)
	site := api.Site{ID: "default", Name: "Default"}

	cases := []struct {
		name       string
		err        humane.Error
		wantStores int
	}{
		{name: "a load that worked is kept", wantStores: 1},
		{name: "a load that failed is not", err: humane.New("The load failed.", "Try again.")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cache := &dashboardmocks.Cache{}
			loader := dashboardmocks.NewLoader(dashboard.Snapshot{FetchedAt: at})
			loader.Partials = []dashboard.Snapshot{{Pending: map[dashboard.Part]bool{dashboard.PartStats: true}}}
			loader.LoadFunc = func(_ context.Context, asked api.Site) (dashboard.Snapshot, humane.Error) {
				return dashboard.Snapshot{FetchedAt: at, Site: asked}, tc.err
			}

			delivered := 0
			stream := support.StreamSnapshots(t.Context(), loader, func(api.Site) dashboard.SnapshotCache { return cache })

			snapshot, loadErr := stream(site, func(dashboard.Snapshot) { delivered++ })
			if (loadErr != nil) != (tc.err != nil) || snapshot.Site != site || delivered != 1 {
				t.Errorf("stream: err=%v site=%+v delivered=%d", loadErr, snapshot.Site, delivered)
			}

			if cache.Stores() != tc.wantStores {
				t.Errorf("stores = %d, want %d", cache.Stores(), tc.wantStores)
			}
		})
	}
}
