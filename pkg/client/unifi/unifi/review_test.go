package unifi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

func TestSuccessThatIsNotAListIsAnError(t *testing.T) {
	t.Parallel()

	bodies := []struct {
		name string
		body string
	}{
		{name: "login page", body: "<html><body>Sign in to UniFi</body></html>"},
		{name: "an object that is no list envelope", body: `{"error":"nope"}`},
		{name: "a string", body: `"hello"`},
		{name: "a list of the wrong things", body: `{"data":"not a list"}`},
	}

	site := api.Site{ID: "s", Name: "Default", InternalReference: "default"}

	for _, tc := range bodies {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				_, _ = writer.Write([]byte(tc.body))
			}))
			t.Cleanup(server.Close)

			client := unifi.New(server.URL, unifi.WithRetryBackoff(time.Millisecond))

			calls := []struct {
				name string
				call func() (int, error)
			}{
				{name: "Sites", call: func() (int, error) { got, err := client.Sites(t.Context()); return len(got), asError(err) }},
				{name: "Devices", call: func() (int, error) { got, err := client.Devices(t.Context(), site); return len(got), asError(err) }},
				{name: "Clients", call: func() (int, error) { got, err := client.Clients(t.Context(), site); return len(got), asError(err) }},
				{name: "ListResourceSummaries", call: func() (int, error) {
					got, err := client.ListResourceSummaries(t.Context(), site, descriptor(t, resource.KindNetwork))

					return len(got), asError(err)
				}},
			}

			for _, call := range calls {
				count, err := call.call()
				if err == nil {
					t.Errorf("%s returned %d items and no error for a response that is not a list", call.name, count)

					continue
				}

				if !strings.Contains(fmt.Sprintf("%+v", err), "not the JSON this version of unifi-cli expects") && !strings.Contains(err.Error(), "cannot be listed") {
					t.Errorf("%s error = %v", call.name, err)
				}
			}
		})
	}
}

func TestPagingWithoutTotalCount(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		items        int
		pageSize     int
		wantRequests int32
	}{
		{name: "several full pages and a short one", items: 23, pageSize: 5, wantRequests: 5},
		{name: "a full last page needs one more request", items: 10, pageSize: 5, wantRequests: 3},
		{name: "one short page", items: 3, pageSize: 5, wantRequests: 1},
		{name: "nothing", items: 0, pageSize: 5, wantRequests: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var requests atomic.Int32

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				requests.Add(1)

				offset, _ := strconv.Atoi(request.URL.Query().Get("offset"))
				limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
				page := []api.Site{}

				for index := offset; index < min(offset+limit, tc.items); index++ {
					page = append(page, api.Site{ID: strconv.Itoa(index), Name: "Site " + strconv.Itoa(index)})
				}

				// An envelope that names no total at all.
				_ = json.NewEncoder(writer).Encode(map[string]any{"data": page})
			}))
			t.Cleanup(server.Close)

			sites, err := unifi.New(server.URL, unifi.WithPageSize(tc.pageSize)).Sites(t.Context())
			if err != nil || len(sites) != tc.items {
				t.Fatalf("got %d sites, want %d (%v)", len(sites), tc.items, err)
			}

			for index, site := range sites {
				if site.ID != strconv.Itoa(index) {
					t.Fatalf("site %d has ID %q", index, site.ID)
				}
			}

			if got := requests.Load(); got != tc.wantRequests {
				t.Errorf("%d requests, want %d", got, tc.wantRequests)
			}
		})
	}
}

// TestTrafficDirection pins what Tx and Rx mean: they count from the network
// equipment's side. The fixture's numbers differ by an order of magnitude
// between the directions, so a swap cannot go unnoticed.
func TestTrafficDirection(t *testing.T) {
	t.Parallel()

	sources := []struct {
		name    string
		options []mockcontroller.Option
	}{
		{name: "internal API"},
		{name: "official API only", options: []mockcontroller.Option{mockcontroller.WithFailure("/api/", http.StatusNotFound)}},
	}

	for _, source := range sources {
		t.Run("device, "+source.name, func(t *testing.T) {
			t.Parallel()

			core := newFixture(t, source.options...).device("Core Switch")

			// 169.8 Mbit/s flow toward the clients, 28.2 Mbit/s come back.
			if core.TxRateBps != 169_808_000 || core.RxRateBps != 28_209_000 {
				t.Errorf("Tx = %d, Rx = %d; want Tx 169808000 (toward clients) and Rx 28209000 (from clients)", core.TxRateBps, core.RxRateBps)
			}
		})
	}

	fixture := newFixture(t)

	t.Run("ports", func(t *testing.T) {
		t.Parallel()

		core := fixture.device("Core Switch")
		camera, uplink := port(t, core, 9), port(t, core, 25)

		// A camera uploads video: little goes out of its port, much comes in.
		if camera.TxRateBps != 38_000 || camera.RxRateBps != 2_800_000 || camera.TxBytes >= camera.RxBytes {
			t.Errorf("camera port: Tx %d, Rx %d", camera.TxRateBps, camera.RxRateBps)
		}

		// The uplink port mirrors the device: what the device sends to its
		// clients it first receives on the uplink.
		if uplink.RxRateBps != core.TxRateBps || uplink.TxRateBps != core.RxRateBps {
			t.Errorf("uplink port: Tx %d, Rx %d; device: Tx %d, Rx %d", uplink.TxRateBps, uplink.RxRateBps, core.TxRateBps, core.RxRateBps)
		}
	})

	t.Run("clients", func(t *testing.T) {
		t.Parallel()

		gaming, camera := fixture.clientNamed("Gaming PC"), fixture.clientNamed("Camera Front Door")

		// A download: 61.5 Mbit/s to the client, 2.4 Mbit/s from it.
		if gaming.TxRateBps != 61_500_000 || gaming.RxRateBps != 2_400_000 {
			t.Errorf("Gaming PC: Tx %d, Rx %d", gaming.TxRateBps, gaming.RxRateBps)
		}

		if camera.TxRateBps != 38_000 || camera.RxRateBps != 2_800_000 || camera.TxBytes >= camera.RxBytes {
			t.Errorf("camera: Tx %d, Rx %d", camera.TxRateBps, camera.RxRateBps)
		}
	})

	t.Run("internet connection", func(t *testing.T) {
		t.Parallel()

		stats, err := fixture.client.Stats(t.Context(), fixture.site)
		if err != nil {
			t.Fatal(err)
		}

		// On a WAN the equipment's Tx is the upload. The gateway sends
		// 28.2 Mbit/s out and receives 169.8 Mbit/s.
		if wan := stats.WANs[0]; wan.TxRateBps != 28_209_000 || wan.RxRateBps != 169_808_000 {
			t.Errorf("WAN: Tx %d (upload), Rx %d (download)", wan.TxRateBps, wan.RxRateBps)
		}

		last := len(stats.Download) - 1
		if stats.Download[last].Value < 4*stats.Upload[last].Value {
			t.Errorf("series: download %v, upload %v at the evening peak", stats.Download[last].Value, stats.Upload[last].Value)
		}
	})
}

func TestErrorsReadLikeSentences(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)
	viewer := fixture.newClient(mockcontroller.DefaultReadOnlyAPIKey)
	core := fixture.device("Core Switch")
	name := "x"
	policies := descriptor(t, resource.KindFirewallPolicy)

	cases := []struct {
		name string
		err  interface{ Display() string }
		want string
	}{
		{name: "internal API write with a read-only key", err: viewer.SetPort(t.Context(), fixture.site, core, 9, api.PortPatch{Name: &name}), want: "this API key is read-only"},
		{name: "official API write with a read-only key", err: viewer.DeviceAction(t.Context(), fixture.site, core, api.DeviceActionRestart), want: "view-only administrator"},
		{name: "delete names the ID as an ID", err: fixture.client.DeleteResource(t.Context(), fixture.site, policies, "0000-missing"), want: `The firewall policy with the ID "0000-missing" cannot be deleted.`},
		{name: "unknown internal code is spelled out", err: fixture.client.ClientAction(t.Context(), fixture.site, api.Client{Name: "Ghost", MAC: "02:00:00:00:00:00"}, api.ClientActionBlock), want: "the client is not known"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.err == nil {
				t.Fatal("the call succeeded")
			}

			display := tc.err.Display()
			if !strings.Contains(display, tc.want) {
				t.Errorf("display misses %q:\n%s", tc.want, display)
			}

			for _, internal := range []string{"/api/s/", "/integration/v1/", "PUT ", "POST ", "DELETE ", "HTTP 4", "api.err."} {
				if strings.Contains(display, internal) {
					t.Errorf("display shows request internals (%q):\n%s", internal, display)
				}
			}
		})
	}
}

func TestDefaultClientSharesReads(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)

	// Exactly what the application builds: no cache option at all.
	client := unifi.New(fixture.url, unifi.WithAPIKey(mockcontroller.DefaultAPIKey))

	steps := []struct {
		name string
		call func() error
		want int
	}{
		{name: "first device listing", call: func() error { _, err := client.Devices(t.Context(), fixture.site); return asError(err) }, want: 5},
		{name: "second device listing", call: func() error { _, err := client.Devices(t.Context(), fixture.site); return asError(err) }, want: 0},
		{name: "sites", call: func() error { _, err := client.Sites(t.Context()); return asError(err) }, want: 1},
		{name: "sites again", call: func() error { _, err := client.Sites(t.Context()); return asError(err) }, want: 0},
		{name: "events", call: func() error {
			_, err := client.Events(t.Context(), fixture.site, api.EventQuery{})
			return asError(err)
		}, want: 1},
		{name: "the same event query a moment later", call: func() error {
			time.Sleep(20 * time.Millisecond)

			_, err := client.Events(t.Context(), fixture.site, api.EventQuery{})

			return asError(err)
		}, want: 0},
	}

	for _, step := range steps {
		fixture.mock.ResetRequests()

		if err := step.call(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}

		if got := fixture.mock.RequestCount(); got != step.want {
			t.Errorf("%s: %d requests, want %d: %v", step.name, got, step.want, fixture.mock.Requests())
		}
	}
}

// TestOfficialOnlyDeviceDetailsAreNeverStale pins that device details from
// the official API, which carry port link state, are only reused within the
// short response cache and never across a write.
func TestOfficialOnlyDeviceDetailsAreNeverStale(t *testing.T) {
	t.Parallel()

	count := func(fixture *fixture) (details, statistics int) {
		for key, times := range fixture.mock.Requests() {
			switch {
			case strings.HasSuffix(key, "/statistics/latest"):
				statistics += times
			case strings.Contains(key, "/devices/") && strings.HasPrefix(key, "GET "):
				details += times
			}
		}

		return details, statistics
	}

	list := func(t *testing.T, fixture *fixture, client *unifi.Client) {
		t.Helper()

		devices, err := client.Devices(t.Context(), fixture.site)
		if err != nil || len(devices) != 9 || len(devices[1].Ports) != 26 {
			t.Fatalf("%d devices, %v", len(devices), err)
		}
	}

	// Nine devices; seven are online and have statistics.
	t.Run("without the response cache every listing reads them", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t, mockcontroller.WithFailure("/api/", http.StatusNotFound))
		client := fixture.newClient(mockcontroller.DefaultAPIKey, unifi.WithCacheTTL(0))

		for range 2 {
			fixture.mock.ResetRequests()
			list(t, fixture, client)

			if details, statistics := count(fixture); details != 9 || statistics != 7 {
				t.Errorf("%d detail and %d statistics requests, want 9 and 7", details, statistics)
			}
		}
	})

	t.Run("they expire with the response cache", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t, mockcontroller.WithFailure("/api/", http.StatusNotFound))
		client := fixture.newClient(mockcontroller.DefaultAPIKey, unifi.WithCacheTTL(150*time.Millisecond))

		steps := []struct {
			name string
			wait time.Duration
			want int
		}{
			{name: "first listing", want: 9},
			{name: "within the time to live", want: 0},
			{name: "after the time to live", wait: 250 * time.Millisecond, want: 9},
		}

		for _, step := range steps {
			time.Sleep(step.wait)
			fixture.mock.ResetRequests()
			list(t, fixture, client)

			if details, _ := count(fixture); details != step.want {
				t.Errorf("%s: %d detail requests, want %d", step.name, details, step.want)
			}
		}
	})

	t.Run("a write drops them at once", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t, mockcontroller.WithFailure("/api/", http.StatusNotFound))
		client := fixture.newClient(mockcontroller.DefaultAPIKey, unifi.WithCacheTTL(time.Hour))

		list(t, fixture, client)

		core := fixture.device("Core Switch")
		if err := client.CyclePort(t.Context(), fixture.site, core, 9); err != nil {
			t.Fatalf("CyclePort() error = %v", err)
		}

		fixture.mock.ResetRequests()
		list(t, fixture, client)

		if details, statistics := count(fixture); details != 9 || statistics != 7 {
			t.Errorf("after a write: %d detail and %d statistics requests, want all 9 and 7 read again", details, statistics)
		}
	})
}
