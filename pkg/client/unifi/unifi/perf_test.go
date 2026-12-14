package unifi_test

import (
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// perfLatency is the round trip time of the mock controller in these tests.
// A LAN console answers faster and the cloud connector much slower; what the
// tests pin is how many round trips an operation needs and how many of them
// it has to wait for one after the other.
const perfLatency = 50 * time.Millisecond

// dashboardLoad issues the calls of one dashboard refresh the way the
// loader does: concurrently on one client.
func dashboardLoad(t *testing.T, client *unifi.Client, site api.Site) {
	t.Helper()

	var group sync.WaitGroup

	group.Go(func() {
		if _, err := client.Devices(t.Context(), site); err != nil {
			t.Errorf("Devices() error = %v", err)
		}
	})
	group.Go(func() {
		if _, err := client.Clients(t.Context(), site); err != nil {
			t.Errorf("Clients() error = %v", err)
		}
	})
	group.Go(func() {
		if _, err := client.Stats(t.Context(), site); err != nil {
			t.Errorf("Stats() error = %v", err)
		}
	})
	group.Go(func() {
		if _, err := client.Events(t.Context(), site, api.EventQuery{Limit: 50}); err != nil {
			t.Errorf("Events() error = %v", err)
		}
	})
	group.Wait()
}

// duplicates lists the requests the mock received more than once.
func duplicates(requests map[string]int) []string {
	repeated := []string{}

	for _, key := range slices.Sorted(maps.Keys(requests)) {
		if requests[key] > 1 {
			repeated = append(repeated, fmt.Sprintf("%dx %s", requests[key], key))
		}
	}

	return repeated
}

func TestDashboardLoadCost(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		options      []unifi.Option
		wantRequests int
		maxWall      time.Duration
	}{
		// Ten distinct requests in two waves of at most six. Before requests
		// were shared and issued concurrently this took 13 requests and
		// five round trips in a row (265 ms at this latency).
		{name: "default", wantRequests: 10, maxWall: 5 * perfLatency},
		{name: "without blocked clients", options: []unifi.Option{unifi.WithBlockedClients(false)}, wantRequests: 9, maxWall: 5 * perfLatency},
		{name: "ten at once is one round trip", options: []unifi.Option{unifi.WithMaxConcurrency(10)}, wantRequests: 10, maxWall: 4 * perfLatency},
		{name: "one at a time still shares requests", options: []unifi.Option{unifi.WithMaxConcurrency(1)}, wantRequests: 10, maxWall: 16 * perfLatency},
		{name: "without sharing every call fetches for itself", options: []unifi.Option{unifi.WithCacheTTL(0)}, wantRequests: 13, maxWall: 7 * perfLatency},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// Shared CI machines under the race detector add tens of
			// milliseconds; the request count below is the exact check.
			maxWall := tc.maxWall
			if os.Getenv("CI") != "" {
				maxWall *= 3
			}

			// A scheduling stall can slow a single run to many times the
			// ideal wall time. Calls that wait on each other in turn are slow
			// on every run, so the best of a few attempts still catches them.
			const attempts = 3

			var elapsed time.Duration

			for attempt := range attempts {
				fixture := newFixture(t, mockcontroller.WithLatency(perfLatency))
				client := fixture.newClient(mockcontroller.DefaultAPIKey, tc.options...)

				fixture.mock.ResetRequests()

				started := time.Now()
				dashboardLoad(t, client, fixture.site)
				elapsed = time.Since(started)

				requests := fixture.mock.Requests()
				if got := fixture.mock.RequestCount(); got != tc.wantRequests {
					t.Errorf("%d requests, want %d:\n%s", got, tc.wantRequests, strings.Join(slices.Sorted(maps.Keys(requests)), "\n"))
				}

				if repeated := duplicates(requests); len(repeated) > 0 && tc.wantRequests <= 10 {
					t.Errorf("requests sent more than once: %v", repeated)
				}

				t.Logf("attempt %d: %d requests in %s", attempt+1, fixture.mock.RequestCount(), elapsed.Round(time.Millisecond))

				if elapsed <= maxWall {
					return
				}
			}

			t.Errorf("took %s on the last of %d attempts, want at most %s", elapsed.Round(time.Millisecond), attempts, maxWall)
		})
	}
}

func TestResponsesAreReusedUntilAWrite(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)
	client := fixture.newClient(mockcontroller.DefaultAPIKey, unifi.WithCacheTTL(time.Hour))

	steps := []struct {
		name string
		act  func()
		want int
	}{
		{name: "first load", act: func() { dashboardLoad(t, client, fixture.site) }, want: 10},
		{name: "second load within the time to live", act: func() { dashboardLoad(t, client, fixture.site) }, want: 0},
		{name: "a different event query is a different request", act: func() {
			_, _ = client.Events(t.Context(), fixture.site, api.EventQuery{Limit: 7})
		}, want: 1},
		{name: "a write and the load after it", act: func() {
			kindle := clientOf(t, client, fixture.site, "Kindle")
			if err := client.ClientAction(t.Context(), fixture.site, kindle, api.ClientActionBlock); err != nil {
				t.Errorf("ClientAction() error = %v", err)
			}

			dashboardLoad(t, client, fixture.site)
		}, want: 11},
		{name: "a port patch reads the device fresh and writes", act: func() {
			name := "Fresh"
			if err := client.SetPort(t.Context(), fixture.site, api.Device{Name: "Core Switch", MAC: "02:15:6d:00:01:02"}, 9, api.PortPatch{Name: &name}); err != nil {
				t.Errorf("SetPort() error = %v", err)
			}
		}, want: 2},
	}

	for _, step := range steps {
		fixture.mock.ResetRequests()
		step.act()

		if got := fixture.mock.RequestCount(); got != step.want {
			t.Fatalf("%s: %d requests, want %d:\n%s", step.name, got, step.want, strings.Join(slices.Sorted(maps.Keys(fixture.mock.Requests())), "\n"))
		}
	}

	if kindle := clientOf(t, client, fixture.site, "Kindle"); !kindle.Blocked {
		t.Errorf("the block is not visible after the write: %+v", kindle)
	}
}

func clientOf(t *testing.T, client *unifi.Client, site api.Site, name string) api.Client {
	t.Helper()

	clients, err := client.Clients(t.Context(), site)
	if err != nil {
		t.Fatal(err)
	}

	for _, candidate := range clients {
		if candidate.Name == name {
			return candidate
		}
	}

	t.Fatalf("client %q not found", name)

	return api.Client{}
}

func TestConcurrentIdenticalCallsShareRequests(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t, mockcontroller.WithLatency(perfLatency))
	fixture.mock.ResetRequests()

	var group sync.WaitGroup

	for range 8 {
		group.Go(func() {
			if devices, err := fixture.client.Devices(t.Context(), fixture.site); err != nil || len(devices) != 9 {
				t.Errorf("Devices() = %d devices, %v", len(devices), err)
			}
		})
	}

	group.Wait()

	requests := fixture.mock.Requests()
	if len(requests) != 5 || fixture.mock.RequestCount() != 5 {
		t.Errorf("8 concurrent Devices() calls cost %d requests, want the 5 of one call: %v", fixture.mock.RequestCount(), duplicates(requests))
	}
}

func TestResourceListingCost(t *testing.T) {
	t.Parallel()

	policies := func(t *testing.T) resource.Descriptor { return descriptor(t, resource.KindFirewallPolicy) }

	cases := []struct {
		name      string
		pageSize  int
		summaries bool
		kind      api.Kind
		want      int
	}{
		{name: "summaries are one page", summaries: true, kind: resource.KindFirewallPolicy, want: 1},
		{name: "summaries are exactly the list pages", pageSize: 5, summaries: true, kind: resource.KindFirewallPolicy, want: 3},
		{name: "full objects cost one request per item more", kind: resource.KindFirewallPolicy, want: 14},
		{name: "internal kinds are one request either way", summaries: true, kind: resource.KindPortProfile, want: 1},
		{name: "internal kinds have no item requests", kind: resource.KindPortProfile, want: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fixture := newFixture(t)
			client := fixture.newClient(mockcontroller.DefaultAPIKey, unifi.WithPageSize(tc.pageSize))
			kind := descriptor(t, tc.kind)

			fixture.mock.ResetRequests()

			list := client.ListResources
			if tc.summaries {
				list = client.ListResourceSummaries
			}

			manifests, err := list(t.Context(), fixture.site, kind)
			if err != nil || len(manifests) == 0 {
				t.Fatalf("got %d manifests, %v", len(manifests), err)
			}

			if got := fixture.mock.RequestCount(); got != tc.want {
				t.Errorf("%d requests, want %d", got, tc.want)
			}
		})
	}

	t.Run("summaries carry the list fields only", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)

		summaries, err := fixture.client.ListResourceSummaries(t.Context(), fixture.site, policies(t))
		if err != nil || len(summaries) != 13 {
			t.Fatalf("got %d summaries, %v", len(summaries), err)
		}

		full, err := fixture.client.ListResources(t.Context(), fixture.site, policies(t))
		if err != nil || len(full) != 13 {
			t.Fatalf("got %d manifests, %v", len(full), err)
		}

		for index, summary := range summaries {
			if summary.Metadata.ID != full[index].Metadata.ID || summary.Metadata.Name != full[index].Metadata.Name || summary.Spec["enabled"] == nil || summary.Spec["action"] == nil {
				t.Fatalf("summary %d = %+v", index, summary)
			}

			if summary.Spec["loggingEnabled"] != nil || full[index].Spec["loggingEnabled"] == nil {
				t.Fatalf("summary %d has detail fields, or the full object lacks them", index)
			}
		}
	})
}

func TestGetResource(t *testing.T) {
	t.Parallel()

	for _, registered := range resource.Builtin().All() {
		t.Run(string(registered.Kind), func(t *testing.T) {
			t.Parallel()

			fixture := newFixture(t)

			summaries, err := fixture.client.ListResourceSummaries(t.Context(), fixture.site, registered)
			if err != nil || len(summaries) == 0 {
				t.Fatalf("got %d summaries, %v", len(summaries), err)
			}

			full, err := fixture.client.ListResources(t.Context(), fixture.site, registered)
			if err != nil {
				t.Fatalf("ListResources() error = %v", err)
			}

			fresh := fixture.newClient(mockcontroller.DefaultAPIKey)
			fixture.mock.ResetRequests()

			last := len(summaries) - 1

			manifest, err := fresh.GetResource(t.Context(), fixture.site, registered, summaries[last].Metadata.ID)
			if err != nil {
				t.Fatalf("GetResource() error = %v", err)
			}

			if !reflect.DeepEqual(manifest, full[last]) {
				t.Errorf("manifest =\n%+v, want the full object\n%+v", manifest, full[last])
			}

			if got := fixture.mock.RequestCount(); got != 1 {
				t.Errorf("%d requests, want 1", got)
			}

			_, missingErr := fresh.GetResource(t.Context(), fixture.site, registered, "does-not-exist")
			requireAdvice(t, missingErr, "cannot be read", "get` to check that the object still exists")

			if !transport.IsNotFound(missingErr) {
				t.Errorf("error = %v, want a 404 in its cause chain", missingErr)
			}
		})
	}

	t.Run("an object of another kind in the same collection is not found", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)

		servers, err := fixture.client.ListResourceSummaries(t.Context(), fixture.site, descriptor(t, resource.KindVPNServer))
		if err != nil || len(servers) == 0 {
			t.Fatal(err)
		}

		_, getErr := fixture.client.GetResource(t.Context(), fixture.site, descriptor(t, resource.KindInternet), servers[0].Metadata.ID)
		if getErr == nil || !transport.IsNotFound(getErr) {
			t.Errorf("a VPN server was returned as an internet connection: %v", getErr)
		}
	})
}

func TestHundredItemKind(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t, mockcontroller.WithLatency(perfLatency))
	networks := descriptor(t, resource.KindNetwork)

	var group sync.WaitGroup

	for index := range 94 {
		group.Go(func() {
			manifest := api.Manifest{Metadata: api.Metadata{Name: fmt.Sprintf("bulk-%03d", index)}, Spec: map[string]any{"management": "GATEWAY", "enabled": true, "vlanId": int64(200 + index)}}
			if _, err := fixture.client.CreateResource(t.Context(), fixture.site, networks, manifest); err != nil {
				t.Errorf("CreateResource() error = %v", err)
			}
		})
	}

	group.Wait()

	cases := []struct {
		name         string
		list         func() ([]api.Manifest, error)
		wantRequests int
		maxWall      time.Duration
	}{
		// One page: a single round trip however many objects there are.
		{name: "summaries", wantRequests: 1, maxWall: 3 * perfLatency, list: func() ([]api.Manifest, error) {
			manifests, err := fixture.newClient(mockcontroller.DefaultAPIKey).ListResourceSummaries(t.Context(), fixture.site, networks)

			return manifests, asError(err)
		}},
		// One page and 100 items, six at a time: 18 round trips in a row.
		{name: "full objects", wantRequests: 101, maxWall: 30 * perfLatency, list: func() ([]api.Manifest, error) {
			manifests, err := fixture.newClient(mockcontroller.DefaultAPIKey).ListResources(t.Context(), fixture.site, networks)

			return manifests, asError(err)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fixture.mock.ResetRequests()

			started := time.Now()
			manifests, err := tc.list()
			elapsed := time.Since(started)

			if err != nil || len(manifests) != 100 {
				t.Fatalf("got %d manifests, %v", len(manifests), err)
			}

			if got := fixture.mock.RequestCount(); got != tc.wantRequests {
				t.Errorf("%d requests, want %d", got, tc.wantRequests)
			}

			// Shared CI machines under the race detector add tens of
			// milliseconds; the request count above is the exact check.
			maxWall := tc.maxWall
			if os.Getenv("CI") != "" {
				maxWall *= 3
			}

			if elapsed > maxWall {
				t.Errorf("took %s, want at most %s", elapsed.Round(time.Millisecond), maxWall)
			}

			t.Logf("%d requests in %s", fixture.mock.RequestCount(), elapsed.Round(time.Millisecond))
		})
	}
}
