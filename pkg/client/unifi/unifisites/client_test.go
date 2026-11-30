package unifisites_test

import (
	"context"
	"net/http"
	"sync"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi/unifisites"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// The cached site and what the controller knows now.
func stale() api.Site { return api.Site{ID: "old", Name: "Default", InternalReference: "default"} }
func fresh() api.Site { return api.Site{ID: "new", Name: "Default", InternalReference: "default"} }

// notFound is the failure of a call the controller answered with 404.
func notFound() humane.Error {
	return humane.Wrap(&transport.StatusError{StatusCode: http.StatusNotFound, Method: http.MethodGet, Path: "/sites/old/clients"},
		"The controller does not know this.", "Check that it still exists.")
}

// harness counts the refreshes of a wrapped mock.
type harness struct {
	mu        sync.Mutex
	inner     *mocks.Client
	refreshes int
	current   []api.Site
	refreshOK bool
}

func newHarness() *harness {
	return &harness{inner: mocks.NewClient(), current: []api.Site{fresh()}, refreshOK: true}
}

func (harness *harness) client() *unifisites.Client {
	return unifisites.New(harness.inner, func(context.Context) ([]api.Site, humane.Error) {
		harness.mu.Lock()
		defer harness.mu.Unlock()

		harness.refreshes++

		if !harness.refreshOK {
			return nil, humane.New("The sites cannot be listed.", "Try again.")
		}

		return harness.current, nil
	})
}

func (harness *harness) refreshed() int {
	harness.mu.Lock()
	defer harness.mu.Unlock()

	return harness.refreshes
}

func TestStaleSiteIsReplacedOnce(t *testing.T) {
	t.Parallel()

	harness := newHarness()

	var seen []string

	harness.inner.ClientsFunc = func(_ context.Context, site api.Site) ([]api.Client, humane.Error) {
		seen = append(seen, site.ID)

		if site.ID == "old" {
			return nil, notFound()
		}

		return []api.Client{{Name: "nas"}}, nil
	}

	client := harness.client()

	clients, failure := client.Clients(t.Context(), stale())
	if failure != nil || len(clients) != 1 {
		t.Fatalf("Clients = %v, %v; want the retried call to succeed", clients, failure)
	}

	// The next call goes straight to the fresh site, without another refresh.
	if _, again := client.Clients(t.Context(), stale()); again != nil {
		t.Fatalf("second Clients: %v", again)
	}

	if got := len(seen); got != 3 || seen[0] != "old" || seen[1] != "new" || seen[2] != "new" || harness.refreshed() != 1 {
		t.Errorf("calls went to %v with %d refreshes, want old, new, new with one refresh", seen, harness.refreshed())
	}
}

func TestOtherFailuresComeBackUnchanged(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		failure       humane.Error
		current       []api.Site
		refreshFails  bool
		wantRefreshes int
	}{
		{name: "a failure that is not a 404 is not looked into", failure: humane.New("The controller is down.", "Wait."), current: []api.Site{fresh()}},
		{name: "a 404 while the site still has its identifier is about something else", failure: notFound(), current: []api.Site{stale()}, wantRefreshes: 1},
		{name: "a 404 for a site that is gone", failure: notFound(), current: []api.Site{{ID: "x", Name: "Elsewhere"}}, wantRefreshes: 1},
		{name: "a 404 when the sites cannot be listed either", failure: notFound(), refreshFails: true, wantRefreshes: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			harness := newHarness()
			harness.current, harness.refreshOK = tc.current, !tc.refreshFails

			calls := 0
			harness.inner.DevicesFunc = func(context.Context, api.Site) ([]api.Device, humane.Error) {
				calls++

				return nil, tc.failure
			}

			client := harness.client()

			for range 2 {
				if _, failure := client.Devices(t.Context(), stale()); failure == nil || failure.Error() != tc.failure.Error() {
					t.Fatalf("Devices error = %v, want the original failure", failure)
				}
			}

			if calls != 2 || harness.refreshed() != tc.wantRefreshes {
				t.Errorf("%d calls and %d refreshes, want 2 calls and %d refreshes", calls, harness.refreshed(), tc.wantRefreshes)
			}
		})
	}
}

func TestEveryMethodRecovers(t *testing.T) {
	t.Parallel()

	descriptor := resource.Descriptor{}

	// Each method fails with 404 for the stale site and succeeds for the
	// fresh one; the wrapper has to end on the fresh site for all of them.
	fail := func(site api.Site) humane.Error {
		if site.ID == "old" {
			return notFound()
		}

		return nil
	}

	cases := []struct {
		name string
		arm  func(inner *mocks.Client)
		call func(ctx context.Context, client *unifisites.Client) humane.Error
	}{
		{name: "Devices", arm: func(inner *mocks.Client) {
			inner.DevicesFunc = func(_ context.Context, site api.Site) ([]api.Device, humane.Error) { return nil, fail(site) }
		}, call: func(ctx context.Context, client *unifisites.Client) humane.Error {
			_, failure := client.Devices(ctx, stale())
			return failure
		}},
		{name: "DeviceAction", arm: func(inner *mocks.Client) {
			inner.DeviceActionFunc = func(_ context.Context, site api.Site, _ api.Device, _ api.DeviceAction) humane.Error {
				return fail(site)
			}
		}, call: func(ctx context.Context, client *unifisites.Client) humane.Error {
			return client.DeviceAction(ctx, stale(), api.Device{}, "")
		}},
		{name: "SetPort", arm: func(inner *mocks.Client) {
			inner.SetPortFunc = func(_ context.Context, site api.Site, _ api.Device, _ int, _ api.PortPatch) humane.Error {
				return fail(site)
			}
		}, call: func(ctx context.Context, client *unifisites.Client) humane.Error {
			return client.SetPort(ctx, stale(), api.Device{}, 1, api.PortPatch{})
		}},
		{name: "CyclePort", arm: func(inner *mocks.Client) {
			inner.CyclePortFunc = func(_ context.Context, site api.Site, _ api.Device, _ int) humane.Error { return fail(site) }
		}, call: func(ctx context.Context, client *unifisites.Client) humane.Error {
			return client.CyclePort(ctx, stale(), api.Device{}, 1)
		}},
		{name: "Clients", arm: func(inner *mocks.Client) {
			inner.ClientsFunc = func(_ context.Context, site api.Site) ([]api.Client, humane.Error) { return nil, fail(site) }
		}, call: func(ctx context.Context, client *unifisites.Client) humane.Error {
			_, failure := client.Clients(ctx, stale())
			return failure
		}},
		{name: "ClientAction", arm: func(inner *mocks.Client) {
			inner.ClientActionFunc = func(_ context.Context, site api.Site, _ api.Client, _ api.ClientAction) humane.Error {
				return fail(site)
			}
		}, call: func(ctx context.Context, client *unifisites.Client) humane.Error {
			return client.ClientAction(ctx, stale(), api.Client{}, "")
		}},
		{name: "Events", arm: func(inner *mocks.Client) {
			inner.EventsFunc = func(_ context.Context, site api.Site, _ api.EventQuery) ([]api.Event, humane.Error) {
				return nil, fail(site)
			}
		}, call: func(ctx context.Context, client *unifisites.Client) humane.Error {
			_, failure := client.Events(ctx, stale(), api.EventQuery{})
			return failure
		}},
		{name: "Stats", arm: func(inner *mocks.Client) {
			inner.StatsFunc = func(_ context.Context, site api.Site) (api.SiteStats, humane.Error) {
				return api.SiteStats{}, fail(site)
			}
		}, call: func(ctx context.Context, client *unifisites.Client) humane.Error {
			_, failure := client.Stats(ctx, stale())
			return failure
		}},
		{name: "Admins", arm: func(inner *mocks.Client) {
			inner.AdminsFunc = func(_ context.Context, site api.Site) ([]api.Admin, humane.Error) { return nil, fail(site) }
		}, call: func(ctx context.Context, client *unifisites.Client) humane.Error {
			_, failure := client.Admins(ctx, stale())
			return failure
		}},
		{name: "ListResources", arm: func(inner *mocks.Client) {
			inner.ListResourcesFunc = func(_ context.Context, site api.Site, _ resource.Descriptor) ([]api.Manifest, humane.Error) {
				return nil, fail(site)
			}
		}, call: func(ctx context.Context, client *unifisites.Client) humane.Error {
			_, failure := client.ListResources(ctx, stale(), descriptor)
			return failure
		}},
		{name: "ListResourceSummaries", arm: func(inner *mocks.Client) {
			inner.ListResourceSummariesFunc = func(_ context.Context, site api.Site, _ resource.Descriptor) ([]api.Manifest, humane.Error) {
				return nil, fail(site)
			}
		}, call: func(ctx context.Context, client *unifisites.Client) humane.Error {
			_, failure := client.ListResourceSummaries(ctx, stale(), descriptor)
			return failure
		}},
		{name: "CreateResource", arm: func(inner *mocks.Client) {
			inner.CreateResourceFunc = func(_ context.Context, site api.Site, _ resource.Descriptor, _ api.Manifest) (api.Manifest, humane.Error) {
				return api.Manifest{}, fail(site)
			}
		}, call: func(ctx context.Context, client *unifisites.Client) humane.Error {
			_, failure := client.CreateResource(ctx, stale(), descriptor, api.Manifest{})
			return failure
		}},
		{name: "UpdateResource", arm: func(inner *mocks.Client) {
			inner.UpdateResourceFunc = func(_ context.Context, site api.Site, _ resource.Descriptor, _ api.Manifest) (api.Manifest, humane.Error) {
				return api.Manifest{}, fail(site)
			}
		}, call: func(ctx context.Context, client *unifisites.Client) humane.Error {
			_, failure := client.UpdateResource(ctx, stale(), descriptor, api.Manifest{})
			return failure
		}},
		{name: "DeleteResource", arm: func(inner *mocks.Client) {
			inner.DeleteResourceFunc = func(_ context.Context, site api.Site, _ resource.Descriptor, _ string) humane.Error {
				return fail(site)
			}
		}, call: func(ctx context.Context, client *unifisites.Client) humane.Error {
			return client.DeleteResource(ctx, stale(), descriptor, "id")
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			harness := newHarness()
			tc.arm(harness.inner)

			if failure := tc.call(t.Context(), harness.client()); failure != nil || harness.refreshed() != 1 {
				t.Errorf("failure %v after %d refreshes, want success after one", failure, harness.refreshed())
			}
		})
	}

	t.Run("Info and Sites pass through", func(t *testing.T) {
		t.Parallel()

		harness := newHarness()
		client := harness.client()

		if _, failure := client.Info(t.Context()); failure != nil {
			t.Errorf("Info: %v", failure)
		}

		if _, failure := client.Sites(t.Context()); failure != nil {
			t.Errorf("Sites: %v", failure)
		}

		if harness.refreshed() != 0 {
			t.Errorf("a call without a site refreshed the sites")
		}
	})
}

func TestConcurrentCallsRefreshOnce(t *testing.T) {
	t.Parallel()

	harness := newHarness()
	harness.inner.StatsFunc = func(_ context.Context, site api.Site) (api.SiteStats, humane.Error) {
		if site.ID == "old" {
			return api.SiteStats{}, notFound()
		}

		return api.SiteStats{}, nil
	}

	client := harness.client()

	var group sync.WaitGroup

	for range 16 {
		group.Go(func() {
			if _, failure := client.Stats(t.Context(), stale()); failure != nil {
				t.Errorf("Stats: %v", failure)
			}
		})
	}

	group.Wait()

	if harness.refreshed() != 1 {
		t.Errorf("%d refreshes, want one", harness.refreshed())
	}
}
