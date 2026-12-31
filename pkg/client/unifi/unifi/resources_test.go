package unifi_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

func TestEvents(t *testing.T) {
	t.Parallel()

	now := mockcontroller.DemoTime()

	cases := []struct {
		name       string
		failPrefix string
		failStatus int
		query      api.EventQuery
		wantCount  int
		wantFirst  string
		wantErr    string
	}{
		{name: "all events", wantCount: 60, wantFirst: "EVT_WU_Connected"},
		{name: "limit", query: api.EventQuery{Limit: 5}, wantCount: 5, wantFirst: "EVT_WU_Connected"},
		{name: "limit beyond one page", query: api.EventQuery{Limit: 1000}, wantCount: 60, wantFirst: "EVT_WU_Connected"},
		{name: "security", query: api.EventQuery{Category: api.CategorySecurity}, wantCount: 9, wantFirst: "EVT_IPS_IpsAlert"},
		{name: "admin audit log", query: api.EventQuery{Category: api.CategoryAdmin}, wantCount: 12, wantFirst: "EVT_AD_Login"},
		{name: "since", query: api.EventQuery{Since: now.Add(-time.Hour)}, wantCount: 8, wantFirst: "EVT_WU_Connected"},
		{name: "category and since", query: api.EventQuery{Category: api.CategoryDevice, Since: now.Add(-2 * time.Hour)}, wantCount: 2, wantFirst: "EVT_AP_Lost_Contact"},
		{name: "legacy fallback", failPrefix: "/v2/", failStatus: 404, wantCount: 60, wantFirst: "EVT_WU_Connected"},
		{name: "legacy fallback with category", failPrefix: "/v2/", failStatus: 404, query: api.EventQuery{Category: api.CategoryAdmin}, wantCount: 12, wantFirst: "EVT_AD_Login"},
		{name: "legacy fallback with limit and since", failPrefix: "/v2/", failStatus: 404, query: api.EventQuery{Limit: 3, Since: now.Add(-time.Hour)}, wantCount: 3, wantFirst: "EVT_WU_Connected"},
		{name: "no fallback on a server error", failPrefix: "/v2/", failStatus: 500, wantErr: `The events of site "Default" cannot be listed.`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fixture := newFixture(t)
			if tc.failPrefix != "" {
				fixture.mock.InjectFailure(tc.failPrefix, tc.failStatus)
			}

			events, err := fixture.client.Events(t.Context(), fixture.site, tc.query)
			if tc.wantErr != "" {
				requireAdvice(t, err, tc.wantErr, "internal API")

				return
			}

			if err != nil {
				t.Fatalf("Events() error = %v", err)
			}

			if len(events) != tc.wantCount || events[0].Key != tc.wantFirst {
				t.Fatalf("got %d events starting with %q, want %d starting with %q", len(events), events[0].Key, tc.wantCount, tc.wantFirst)
			}

			for index, event := range events {
				if index > 0 && event.Time.After(events[index-1].Time) {
					t.Fatalf("events are not sorted newest first at %d", index)
				}

				if event.ID == "" || event.Message == "" || event.Severity == "" || event.Category == "" || event.Time.IsZero() {
					t.Fatalf("incomplete event: %+v", event)
				}

				if tc.query.Category != api.CategoryAll && event.Category != tc.query.Category {
					t.Fatalf("event of category %q in a %q listing", event.Category, tc.query.Category)
				}
			}
		})
	}

	t.Run("fields", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)

		events, err := fixture.client.Events(t.Context(), fixture.site, api.EventQuery{})
		if err != nil {
			t.Fatalf("Events() error = %v", err)
		}

		want := api.Event{
			ID: events[1].ID, Time: now.Add(-11 * time.Minute), Category: api.CategorySecurity, Severity: api.SeverityCritical, Key: "EVT_IPS_IpsAlert",
			Message: "Blocked ET SCAN Suspicious inbound to MSSQL port 1433 from 198.51.100.77 to 203.0.113.42.", Subject: "Dream Machine Pro Max",
		}
		if events[1] != want {
			t.Errorf("event =\n%+v, want\n%+v", events[1], want)
		}

		login := events[slices.IndexFunc(events, func(event api.Event) bool { return event.Key == "EVT_AD_Login" })]
		if login.Actor != "admin" || login.Subject != "admin" || login.Category != api.CategoryAdmin {
			t.Errorf("audit event = %+v", login)
		}
	})

	t.Run("both sources agree on categories", func(t *testing.T) {
		t.Parallel()

		modern := newFixture(t)
		old := newFixture(t, mockcontroller.WithFailure("/v2/", http.StatusNotFound))

		for _, category := range []api.EventCategory{api.CategoryDevice, api.CategoryClient, api.CategorySecurity, api.CategoryAdmin, api.CategoryUpdate, api.CategorySystem} {
			fromLog, logErr := modern.client.Events(t.Context(), modern.site, api.EventQuery{Category: category})
			fromList, listErr := old.client.Events(t.Context(), old.site, api.EventQuery{Category: category})

			if logErr != nil || listErr != nil || len(fromLog) != len(fromList) || len(fromLog) < 5 {
				t.Errorf("category %q: %d from the system log, %d from the legacy list (%v, %v)", category, len(fromLog), len(fromList), logErr, listErr)
			}
		}
	})
}

func TestStats(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)

	stats, err := fixture.client.Stats(t.Context(), fixture.site)
	if err != nil {
		t.Fatalf("Stats() error = %v", err)
	}

	t.Run("health", func(t *testing.T) {
		want := []api.SubsystemHealth{
			{Subsystem: "wlan", Status: "warning", Devices: 4, Offline: 1, Clients: 24},
			{Subsystem: "wan", Status: "ok", Devices: 1, Clients: 46},
			{Subsystem: "www", Status: "ok"},
			{Subsystem: "lan", Status: "ok", Devices: 3, Clients: 22},
			{Subsystem: "vpn", Status: "ok"},
		}
		if !slices.Equal(stats.Health, want) {
			t.Errorf("health =\n%+v, want\n%+v", stats.Health, want)
		}
	})

	t.Run("internet connections", func(t *testing.T) {
		if len(stats.WANs) != 2 {
			t.Fatalf("got %d WANs, want 2", len(stats.WANs))
		}

		fiber, lte := stats.WANs[0], stats.WANs[1]
		fiber.TxRateBps, fiber.RxRateBps = 0, 0

		wantFiber := api.WAN{Name: "WAN", ISP: "Nordlicht Fiber", IP: "203.0.113.42", Up: true, Active: true, LatencyMs: 4, UptimePercent: 99.98, DownloadMbps: 942.6, UploadMbps: 471.3}
		wantLTE := api.WAN{Name: "WAN2", ISP: "Polarnetz Mobile LTE", IP: "100.64.18.7", Up: true, LatencyMs: 38, UptimePercent: 99.41}

		if fiber != wantFiber || lte != wantLTE {
			t.Errorf("WANs =\n%+v\n%+v", fiber, lte)
		}

		if stats.WANs[0].RxRateBps < 1_000_000 || stats.WANs[0].TxRateBps < 100_000 {
			t.Errorf("active WAN rates = %d down, %d up", stats.WANs[0].RxRateBps, stats.WANs[0].TxRateBps)
		}
	})

	series := []struct {
		name   string
		points []api.Point
		min    float64
		max    float64
	}{
		{name: "download", points: stats.Download, min: 1e6, max: 1e9},
		{name: "upload", points: stats.Upload, min: 1e5, max: 5e8},
		{name: "latency", points: stats.Latency, min: 4, max: 45},
		{name: "client count", points: stats.ClientCount, min: 30, max: 46},
	}

	for _, tc := range series {
		t.Run(tc.name, func(t *testing.T) {
			if len(tc.points) != 288 {
				t.Fatalf("got %d points, want 24 hours of 5-minute samples", len(tc.points))
			}

			if last := tc.points[287].Time; !last.Equal(mockcontroller.DemoTime()) {
				t.Errorf("last point at %s, want the controller's now", last)
			}

			for index, point := range tc.points {
				if point.Value < tc.min || point.Value > tc.max {
					t.Fatalf("point %d = %v, want between %v and %v", index, point.Value, tc.min, tc.max)
				}

				if index > 0 && point.Time.Sub(tc.points[index-1].Time) != 5*time.Minute {
					t.Fatalf("point %d is not 5 minutes after its predecessor", index)
				}
			}
		})
	}

	t.Run("top applications", func(t *testing.T) {
		if len(stats.TopApplications) != 10 || stats.TopApplications[0] != (api.Usage{Name: "App 4/94", Bytes: 413_300_000_000}) {
			t.Fatalf("top applications = %+v", stats.TopApplications)
		}

		for index := 1; index < len(stats.TopApplications); index++ {
			if stats.TopApplications[index].Bytes > stats.TopApplications[index-1].Bytes {
				t.Errorf("applications are not sorted by traffic at %d", index)
			}
		}
	})
}

func TestStatsDegraded(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		failPrefix string
		check      func(stats api.SiteStats) bool
		wantErr    string
	}{
		{name: "legacy reports are not needed", failPrefix: "/api/s/default/stat/report", check: func(stats api.SiteStats) bool {
			return len(stats.Health) == 5 && len(stats.WANs) == 2 && len(stats.Download) == 288 && len(stats.Latency) == 288 && len(stats.TopApplications) == 10
		}},
		{name: "no dashboard falls back to the legacy reports", failPrefix: "/v2/api/site/default/aggregated-dashboard", check: func(stats api.SiteStats) bool {
			return len(stats.Download) == 288 && len(stats.Upload) == 288 && len(stats.Latency) == 288 && len(stats.ClientCount) == 288 &&
				stats.TopApplications != nil && len(stats.TopApplications) == 0 &&
				len(stats.WANs) == 2 && stats.WANs[0].ISP == "Nordlicht Fiber" && stats.WANs[0].DownloadMbps == 942.6 && stats.WANs[0].LatencyMs == 4 &&
				stats.WANs[1].ISP == "" && stats.WANs[1].UptimePercent == 99.41
		}},
		{name: "no gateway details", failPrefix: "/api/s/default/stat/device", check: func(stats api.SiteStats) bool {
			return len(stats.WANs) == 1 && stats.WANs[0].ISP == "Nordlicht Fiber" && stats.WANs[0].IP == "203.0.113.42" && stats.WANs[0].Active &&
				stats.WANs[0].DownloadMbps == 942.6 && stats.WANs[0].LatencyMs == 4 && stats.WANs[0].UptimePercent == 99.98
		}},
		{name: "no internal API", failPrefix: "/api/", wantErr: `The statistics of site "Default" cannot be read.`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fixture := newFixture(t, mockcontroller.WithFailure(tc.failPrefix, http.StatusNotFound))

			stats, err := fixture.client.Stats(t.Context(), fixture.site)
			if tc.wantErr != "" {
				requireAdvice(t, err, tc.wantErr, "internal API")

				return
			}

			if err != nil {
				t.Fatalf("Stats() error = %v", err)
			}

			if !tc.check(stats) {
				t.Errorf("stats = %d health, %+v, %d download, %d latency, %d applications",
					len(stats.Health), stats.WANs, len(stats.Download), len(stats.Latency), len(stats.TopApplications))
			}
		})
	}

	t.Run("neither dashboard nor reports leaves the series empty", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t,
			mockcontroller.WithFailure("/v2/api/site/default/aggregated-dashboard", http.StatusNotFound),
			mockcontroller.WithFailure("/api/s/default/stat/report", http.StatusNotFound),
		)

		stats, err := fixture.client.Stats(t.Context(), fixture.site)
		if err != nil || stats.Download == nil || len(stats.Download) != 0 || len(stats.Latency) != 0 || len(stats.Health) != 5 {
			t.Errorf("stats = %d download, %d latency, %d health, %v", len(stats.Download), len(stats.Latency), len(stats.Health), err)
		}
	})

	t.Run("a controller with a different clock still yields series", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)
		skewed := fixture.newClient(mockcontroller.DefaultAPIKey, unifi.WithClock(func() time.Time { return mockcontroller.DemoTime().Add(90 * 24 * time.Hour) }))

		stats, err := skewed.Stats(t.Context(), fixture.site)
		if err != nil || len(stats.Download) != 288 || len(stats.Latency) != 288 {
			t.Errorf("stats = %d download, %d latency, %v", len(stats.Download), len(stats.Latency), err)
		}
	})

	t.Run("second site", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)
		lake := api.Site{Name: mockcontroller.LakeHouseSiteName, InternalReference: mockcontroller.LakeHouseSiteRef}

		stats, err := fixture.client.Stats(t.Context(), lake)
		if err != nil || len(stats.WANs) != 1 || stats.WANs[0].ISP != "Seeblick DSL" || len(stats.TopApplications) != 3 {
			t.Errorf("stats = %+v, %v", stats.WANs, err)
		}
	})
}

func TestAdmins(t *testing.T) {
	t.Parallel()

	now := mockcontroller.DemoTime()
	legacyAdmins := []api.Admin{
		{Name: "admin", Email: "admin@example.net", Role: "admin", SuperAdmin: true, LastLogin: now.Add(-35 * time.Minute)},
		{Name: "viewer", Email: "viewer@example.net", Role: "readonly", LastLogin: now.Add(-72 * time.Hour)},
	}

	cases := []struct {
		name     string
		failures []string
		offRoot  bool
		want     []api.Admin
		wantErr  string
	}{
		{name: "console users", want: []api.Admin{
			{Name: "admin", Email: "admin@example.net", Role: "owner", SuperAdmin: true, LastLogin: now.Add(-35 * time.Minute)},
			{Name: "viewer", Email: "viewer@example.net", Role: "readonly", LastLogin: now.Add(-72 * time.Hour)},
		}},
		{name: "users application missing", failures: []string{mockcontroller.UsersPath}, want: legacyAdmins},
		{name: "controller without the console prefix", offRoot: true, want: legacyAdmins},
		{name: "neither source answers", failures: []string{mockcontroller.UsersPath, "/api/stat/admin"}, wantErr: "The controller's administrators cannot be listed."},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fixture := newFixture(t)
			for _, prefix := range tc.failures {
				fixture.mock.InjectFailure(prefix, http.StatusNotFound)
			}

			client := fixture.client

			if tc.offRoot {
				// A self-hosted controller serves the Network application
				// at the root; there is no users application next to it.
				server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
					if request.URL.Path == "/api/v2/users" {
						t.Errorf("the users application was asked on a controller without the console prefix")
					}

					request.URL.Path = mockcontroller.PathPrefix + request.URL.Path
					fixture.mock.ServeHTTP(writer, request)
				}))
				t.Cleanup(server.Close)

				client = unifi.New(server.URL, unifi.WithAPIKey(mockcontroller.DefaultAPIKey))
			}

			admins, err := client.Admins(t.Context(), fixture.site)
			if tc.wantErr != "" {
				requireAdvice(t, err, tc.wantErr, "internal API")

				return
			}

			if err != nil {
				t.Fatalf("Admins() error = %v", err)
			}

			for index := range admins {
				if admins[index].ID == "" {
					t.Errorf("admin %d has no ID", index)
				}

				admins[index].ID = ""
			}

			if !slices.Equal(admins, tc.want) {
				t.Errorf("admins =\n%+v, want\n%+v", admins, tc.want)
			}
		})
	}
}

func TestListResources(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)

	wantCounts := map[api.Kind]int{
		resource.KindNetwork: 6, resource.KindWifiBroadcast: 3, resource.KindFirewallZone: 8, resource.KindFirewallPolicy: 13,
		resource.KindACLRule: 3, resource.KindDNSPolicy: 8, resource.KindTrafficMatchingList: 3, resource.KindVoucher: 4,
		resource.KindFirewallGroup: 3, resource.KindPortProfile: 5, resource.KindPortForward: 3, resource.KindStaticRoute: 1,
		resource.KindInternet: 2, resource.KindVPNServer: 2, resource.KindVPNClient: 1, resource.KindSiteToSiteVPN: 1,
		resource.KindRadiusProfile: 1, resource.KindDynamicDNS: 1, resource.KindTrafficRule: 3, resource.KindTrafficRoute: 2,
		resource.KindContentFilter: 1, resource.KindQoSRule: 1, resource.KindKnownClient: 44, resource.KindSetting: 18,
	}

	for _, descriptor := range resource.Builtin().All() {
		t.Run(string(descriptor.Kind), func(t *testing.T) {
			t.Parallel()

			manifests, err := fixture.client.ListResources(t.Context(), fixture.site, descriptor)
			if err != nil {
				t.Fatalf("ListResources() error = %v", err)
			}

			if want, known := wantCounts[descriptor.Kind]; known && len(manifests) != want {
				t.Errorf("got %d %s, want %d", len(manifests), descriptor.Plural, want)
			}

			if len(manifests) == 0 {
				t.Fatalf("the fixture has no %s", descriptor.Plural)
			}

			for _, manifest := range manifests {
				if manifest.APIVersion != api.APIVersion || manifest.Kind != descriptor.Kind || manifest.Metadata.Site != "Default" ||
					manifest.Metadata.Name == "" || manifest.Metadata.ID == "" {
					t.Fatalf("incomplete envelope: %+v", manifest)
				}

				for _, field := range append([]string{descriptor.IDField}, descriptor.ReadOnlyFields...) {
					if _, present := manifest.Spec[field]; present {
						t.Fatalf("spec of %q still has the server-managed field %q", manifest.Metadata.Name, field)
					}
				}

				if fmt.Sprint(manifest.Spec[descriptor.NameField]) != manifest.Metadata.Name {
					t.Fatalf("spec field %q = %v, want the name %q", descriptor.NameField, manifest.Spec[descriptor.NameField], manifest.Metadata.Name)
				}

				for field, want := range descriptor.Filter {
					// Kinds that name their configuration keep the filter
					// field, which is observed state, out of the spec.
					if len(descriptor.Configurable) > 0 {
						break
					}

					if manifest.Spec[field] != want {
						t.Fatalf("%q does not match the kind's filter: %s = %v", manifest.Metadata.Name, field, manifest.Spec[field])
					}
				}
			}
		})
	}

	t.Run("numbers keep their type", func(t *testing.T) {
		t.Parallel()

		networks, err := fixture.client.ListResources(t.Context(), fixture.site, descriptor(t, resource.KindNetwork))
		if err != nil {
			t.Fatalf("ListResources() error = %v", err)
		}

		trusted := networks[slices.IndexFunc(networks, func(manifest api.Manifest) bool { return manifest.Metadata.Name == "Trusted" })]
		if vlan, isInt := trusted.Spec["vlanId"].(int64); !isInt || vlan != 10 {
			t.Errorf("vlanId = %#v, want int64(10)", trusted.Spec["vlanId"])
		}

		if enabled, isBool := trusted.Spec["enabled"].(bool); !isBool || !enabled {
			t.Errorf("enabled = %#v", trusted.Spec["enabled"])
		}

		wifi, err := fixture.client.ListResources(t.Context(), fixture.site, descriptor(t, resource.KindWifiBroadcast))
		if err != nil {
			t.Fatalf("ListResources() error = %v", err)
		}

		frequencies := wifi[0].Spec["broadcastingFrequenciesGHz"].([]any)
		if _, isFloat := frequencies[0].(float64); !isFloat || frequencies[1] != int64(5) {
			t.Errorf("frequencies = %#v, want 2.4 as float64 and 5 as int64", frequencies)
		}
	})

	t.Run("second site", func(t *testing.T) {
		t.Parallel()

		sites, err := fixture.client.Sites(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		for kind, want := range map[api.Kind]int{resource.KindNetwork: 2, resource.KindSiteToSiteVPN: 1, resource.KindInternet: 1, resource.KindTrafficRule: 0} {
			manifests, listErr := fixture.client.ListResources(t.Context(), sites[1], descriptor(t, kind))
			if listErr != nil || len(manifests) != want || (want > 0 && manifests[0].Metadata.Site != "Lake House") {
				t.Errorf("%s on the second site: %d, %v", kind, len(manifests), listErr)
			}
		}
	})
}

func TestListResourcesFetchesDetails(t *testing.T) {
	t.Parallel()

	networks := func(t *testing.T) resource.Descriptor { return descriptor(t, resource.KindNetwork) }

	t.Run("official kinds are listed in full and in list order", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)

		manifests, err := fixture.client.ListResources(t.Context(), fixture.site, networks(t))
		if err != nil {
			t.Fatalf("ListResources() error = %v", err)
		}

		names := make([]string, 0, len(manifests))
		for _, manifest := range manifests {
			names = append(names, manifest.Metadata.Name)
		}

		if !slices.Equal(names, []string{"Default", "Trusted", "IoT", "Guest", "Servers", "Management"}) {
			t.Errorf("order = %v", names)
		}

		ipv4, _ := manifests[1].Spec["ipv4Configuration"].(map[string]any)
		dhcp, _ := ipv4["dhcpConfiguration"].(map[string]any)

		if ipv4["hostIpAddress"] != "192.168.10.1" || ipv4["prefixLength"] != int64(24) || dhcp["leaseTimeSeconds"] != int64(86400) ||
			manifests[1].Spec["internetAccessEnabled"] != true || manifests[1].Spec["zoneId"] == nil {
			t.Errorf("spec = %#v", manifests[1].Spec)
		}
	})

	t.Run("many items keep their order across workers", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)
		want := make([]string, 0, 46)
		want = append(want, "Default", "Trusted", "IoT", "Guest", "Servers", "Management")

		for index := range 40 {
			name := fmt.Sprintf("bulk-%02d", index)
			want = append(want, name)

			manifest := api.Manifest{Metadata: api.Metadata{Name: name}, Spec: map[string]any{"management": "GATEWAY", "enabled": true, "vlanId": int64(100 + index), "detailOnly": name}}
			if _, err := fixture.client.CreateResource(t.Context(), fixture.site, networks(t), manifest); err != nil {
				t.Fatalf("CreateResource() error = %v", err)
			}
		}

		paged := fixture.newClient(mockcontroller.DefaultAPIKey, unifi.WithPageSize(7))

		manifests, err := paged.ListResources(t.Context(), fixture.site, networks(t))
		if err != nil || len(manifests) != len(want) {
			t.Fatalf("got %d manifests, want %d (%v)", len(manifests), len(want), err)
		}

		for index, manifest := range manifests {
			if manifest.Metadata.Name != want[index] {
				t.Fatalf("manifest %d is %q, want %q", index, manifest.Metadata.Name, want[index])
			}

			if index >= 6 && manifest.Spec["detailOnly"] != want[index] {
				t.Fatalf("manifest %d lacks the field only the item endpoint returns", index)
			}
		}
	})

	failures := []struct {
		name   string
		status int
	}{
		{name: "not found", status: http.StatusNotFound},
		{name: "method not allowed", status: http.StatusMethodNotAllowed},
		{name: "server error", status: http.StatusInternalServerError},
	}

	for _, tc := range failures {
		t.Run("a failing item endpoint is an error, not a summary: "+tc.name, func(t *testing.T) {
			t.Parallel()

			fixture := newFixture(t)
			fixture.mock.InjectFailure("/integration/v1/sites/"+fixture.site.ID+"/networks/", tc.status)

			manifests, err := fixture.client.ListResources(t.Context(), fixture.site, networks(t))
			requireAdvice(t, err, "Only 0 of 6 objects could be read completely.", "Run the command again")

			var partial *unifi.PartialResultError
			if !errors.As(err, &partial) || partial.Kind != resource.KindNetwork || partial.Total != 6 || len(partial.FailedIDs) != 6 || !slices.IsSorted(partial.FailedIDs) {
				t.Errorf("error = %v, want a PartialResultError naming 6 IDs", err)
			}

			if manifests != nil {
				t.Errorf("summaries were returned next to the error: %d manifests", len(manifests))
			}

			summaries, summaryErr := fixture.client.ListResourceSummaries(t.Context(), fixture.site, networks(t))
			if summaryErr != nil || len(summaries) != 6 {
				t.Errorf("summaries need no item endpoint: %d, %v", len(summaries), summaryErr)
			}
		})
	}

	t.Run("one failing item fails the listing and is named", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)

		summaries, err := fixture.client.ListResourceSummaries(t.Context(), fixture.site, networks(t))
		if err != nil {
			t.Fatal(err)
		}

		broken := summaries[3].Metadata.ID
		fixture.mock.InjectFailure("/integration/v1/sites/"+fixture.site.ID+"/networks/"+broken, http.StatusInternalServerError)

		_, listErr := fixture.client.ListResources(t.Context(), fixture.site, networks(t))

		var partial *unifi.PartialResultError
		if !errors.As(listErr, &partial) || !slices.Equal(partial.FailedIDs, []string{broken}) {
			t.Errorf("error = %v, want a PartialResultError naming %s", listErr, broken)
		}
	})

	t.Run("a canceled context is an error, not a shorter listing", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t, mockcontroller.WithLatency(30*time.Millisecond))

		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()

		started := time.Now()
		manifests, err := fixture.client.ListResources(ctx, fixture.site, descriptor(t, resource.KindFirewallPolicy))

		if err == nil || manifests != nil {
			t.Errorf("got %d manifests and error %v after the context ended", len(manifests), err)
		}

		if elapsed := time.Since(started); elapsed > 5*time.Second {
			t.Errorf("ListResources() took %s to notice its context ended", elapsed)
		}
	})

	t.Run("managed objects are rejected with advice", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)
		policies := descriptor(t, resource.KindFirewallPolicy)

		manifests, err := fixture.client.ListResources(t.Context(), fixture.site, policies)
		if err != nil {
			t.Fatalf("ListResources() error = %v", err)
		}

		shared := 0

		for _, manifest := range manifests {
			if manifest.Metadata.Name != "Allow All Traffic" {
				continue
			}

			shared++

			_, updateErr := fixture.client.UpdateResource(t.Context(), fixture.site, policies, manifest)
			requireAdvice(t, updateErr, "cannot be updated", "unifi export")

			if !transport.IsStatus(updateErr, http.StatusBadRequest) {
				t.Errorf("update error = %v, want a 400 in its cause chain", updateErr)
			}
		}

		if shared != 3 {
			t.Errorf("got %d policies named \"Allow All Traffic\", want 3 with distinct IDs", shared)
		}
	})
}

// lifecycleSpec is a body the mock accepts for a kind, plus fields of each
// number type to follow through the round trip.
func lifecycleSpec(descriptor resource.Descriptor) map[string]any {
	spec := map[string]any{}
	if descriptor.Family == resource.FamilyIntegration {
		spec = mockcontroller.SampleSpec(descriptor.Path)
	}

	spec["enabled"], spec["weight"], spec["ratio"] = true, int64(7), 2.5

	return spec
}

func TestResourceLifecycle(t *testing.T) {
	t.Parallel()

	for _, descriptor := range resource.Builtin().All() {
		if descriptor.Fixed() {
			continue
		}

		t.Run(string(descriptor.Kind), func(t *testing.T) {
			t.Parallel()

			fixture := newFixture(t)
			name := "lifecycle-" + strings.ToLower(string(descriptor.Kind))

			before, err := fixture.client.ListResources(t.Context(), fixture.site, descriptor)
			if err != nil {
				t.Fatalf("ListResources() error = %v", err)
			}

			manifest := api.Manifest{
				APIVersion: api.APIVersion, Kind: descriptor.Kind,
				Metadata: api.Metadata{Name: name},
				Spec:     lifecycleSpec(descriptor),
			}

			created, err := fixture.client.CreateResource(t.Context(), fixture.site, descriptor, manifest)
			if err != nil {
				t.Fatalf("CreateResource() error = %v", err)
			}

			if created.Metadata.ID == "" || created.Metadata.Name != name || created.Metadata.Site != "Default" || created.Kind != descriptor.Kind {
				t.Fatalf("created = %+v", created)
			}

			if created.Spec["weight"] != int64(7) || created.Spec["ratio"] != 2.5 || created.Spec["enabled"] != true {
				t.Errorf("created spec = %#v", created.Spec)
			}

			for field, want := range descriptor.Filter {
				if created.Spec[field] != want {
					t.Errorf("filter field %s = %v, want %q set on create", field, created.Spec[field], want)
				}
			}

			// Firewall policies, DNS policies and vouchers may share names
			// on a real controller, so only the other kinds reject a twin.
			sharesNames := slices.Contains([]api.Kind{resource.KindFirewallPolicy, resource.KindDNSPolicy, resource.KindVoucher}, descriptor.Kind)
			if _, duplicateErr := fixture.client.CreateResource(t.Context(), fixture.site, descriptor, manifest); sharesNames {
				before = append(before, api.Manifest{})

				if duplicateErr != nil {
					t.Errorf("creating a same-named %s failed: %v", descriptor.Singular, duplicateErr)
				}
			} else if duplicateErr == nil || len(duplicateErr.Advice()) == 0 || !strings.Contains(duplicateErr.Error(), name) {
				t.Errorf("duplicate error = %v", duplicateErr)
			}

			created.Spec["weight"] = int64(9)

			updated, err := fixture.client.UpdateResource(t.Context(), fixture.site, descriptor, created)
			if err != nil {
				t.Fatalf("UpdateResource() error = %v", err)
			}

			if updated.Metadata.ID != created.Metadata.ID || updated.Spec["weight"] != int64(9) {
				t.Errorf("updated = %+v", updated)
			}

			listed, err := fixture.client.ListResources(t.Context(), fixture.site, descriptor)
			if err != nil || len(listed) != len(before)+1 {
				t.Fatalf("after create: %d objects, want %d (%v)", len(listed), len(before)+1, err)
			}

			index := slices.IndexFunc(listed, func(candidate api.Manifest) bool { return candidate.Metadata.ID == created.Metadata.ID })
			if index < 0 || listed[index].Spec["weight"] != int64(9) {
				t.Errorf("the update is not visible in the listing")
			}

			if deleteErr := fixture.client.DeleteResource(t.Context(), fixture.site, descriptor, created.Metadata.ID); deleteErr != nil {
				t.Fatalf("DeleteResource() error = %v", deleteErr)
			}

			after, err := fixture.client.ListResources(t.Context(), fixture.site, descriptor)
			if err != nil || len(after) != len(before) {
				t.Errorf("after delete: %d objects, want %d (%v)", len(after), len(before), err)
			}

			deleteErr := fixture.client.DeleteResource(t.Context(), fixture.site, descriptor, created.Metadata.ID)
			if deleteErr == nil || !transport.IsNotFound(deleteErr) {
				t.Errorf("second delete error = %v, want a 404 in its cause chain", deleteErr)
			}

			_, updateErr := fixture.client.UpdateResource(t.Context(), fixture.site, descriptor, created)
			requireAdvice(t, updateErr, "cannot be updated", "unifi export "+descriptor.Plural)

			created.Metadata.ID = ""

			_, updateErr = fixture.client.UpdateResource(t.Context(), fixture.site, descriptor, created)
			requireAdvice(t, updateErr, "has no ID", "unifi apply")
		})
	}
}

func TestSettingResource(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)
	settings := descriptor(t, resource.KindSetting)

	manifests, err := fixture.client.ListResources(t.Context(), fixture.site, settings)
	if err != nil {
		t.Fatalf("ListResources() error = %v", err)
	}

	mgmt := manifests[slices.IndexFunc(manifests, func(manifest api.Manifest) bool { return manifest.Metadata.Name == "mgmt" })]
	if mgmt.Spec["auto_upgrade"] != true || mgmt.Spec["auto_upgrade_hour"] != int64(3) {
		t.Fatalf("mgmt = %#v", mgmt.Spec)
	}

	mgmt.Spec["auto_upgrade_hour"] = int64(5)

	updated, err := fixture.client.UpdateResource(t.Context(), fixture.site, settings, mgmt)
	if err != nil {
		t.Fatalf("UpdateResource() error = %v", err)
	}

	if updated.Spec["auto_upgrade_hour"] != int64(5) || updated.Metadata.Name != "mgmt" || updated.Metadata.ID != mgmt.Metadata.ID || updated.Spec["led_enabled"] != true {
		t.Errorf("updated = %+v", updated)
	}

	_, createErr := fixture.client.CreateResource(t.Context(), fixture.site, settings, mgmt)
	requireAdvice(t, createErr, "A setting cannot be created", "unifi export settings")

	deleteErr := fixture.client.DeleteResource(t.Context(), fixture.site, settings, mgmt.Metadata.ID)
	requireAdvice(t, deleteErr, "A setting cannot be deleted", "unifi export settings")

	readOnly := settings
	readOnly.ReadOnly = true

	_, readOnlyErr := fixture.client.UpdateResource(t.Context(), fixture.site, readOnly, mgmt)
	requireAdvice(t, readOnlyErr, "is read-only", "web interface")
}

func TestErrorMapping(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)
	networks := descriptor(t, resource.KindNetwork)
	profiles := descriptor(t, resource.KindPortProfile)
	rules := descriptor(t, resource.KindTrafficRule)
	stranger := fixture.newClient("not-the-key")
	viewer := fixture.newClient(mockcontroller.DefaultReadOnlyAPIKey)
	named := api.Manifest{Metadata: api.Metadata{Name: "Trunk"}, Spec: map[string]any{}}

	cases := []struct {
		name       string
		call       func() error
		wantStatus int
		problem    string
		advice     string
	}{
		{name: "invalid key on info", call: func() error { _, err := stranger.Info(t.Context()); return asError(err) }, wantStatus: 401, problem: "The controller rejected the API key.", advice: "unifi login"},
		{name: "invalid key on sites", call: func() error { _, err := stranger.Sites(t.Context()); return asError(err) }, wantStatus: 401, problem: "The controller's sites cannot be listed.", advice: "unifi login"},
		{name: "invalid key on a legacy list", call: func() error {
			_, err := stranger.ListResources(t.Context(), fixture.site, profiles)
			return asError(err)
		}, wantStatus: 401, problem: "The port profiles of site", advice: "unifi login"},
		{name: "view-only key creates official", call: func() error {
			_, err := viewer.CreateResource(t.Context(), fixture.site, networks, named)

			return asError(err)
		}, wantStatus: 403, problem: "The API key is not allowed to do this.", advice: "write access"},
		{name: "view-only key creates legacy", call: func() error {
			_, err := viewer.CreateResource(t.Context(), fixture.site, profiles, named)

			return asError(err)
		}, wantStatus: 403, problem: "The API key is not allowed to do this.", advice: "write access"},
		{name: "view-only key deletes v2", call: func() error { return asError(viewer.DeleteResource(t.Context(), fixture.site, rules, "x")) }, wantStatus: 403, problem: "cannot be deleted", advice: "write access"},
		{name: "view-only key restarts", call: func() error {
			return asError(viewer.DeviceAction(t.Context(), fixture.site, api.Device{ID: "x", MAC: "02:15:6d:00:01:02", Name: "Core Switch"}, api.DeviceActionRestart))
		}, wantStatus: 403, problem: `The action "restart" on device "Core Switch" failed.`, advice: "write access"},
		{name: "duplicate legacy name", call: func() error {
			_, err := fixture.client.CreateResource(t.Context(), fixture.site, profiles, named)

			return asError(err)
		}, wantStatus: 400, problem: "The controller already has an object with this name.", advice: "Pick a different name"},
		{name: "unknown site on the official API", call: func() error {
			_, err := fixture.client.Devices(t.Context(), api.Site{ID: "nope", Name: "Nope"})

			return asError(err)
		}, wantStatus: 404, problem: `The devices of site "Nope" cannot be listed.`, advice: "unifi sites get"},
		{name: "unknown site on the internal API", call: func() error {
			_, err := fixture.client.Stats(t.Context(), api.Site{InternalReference: "nope", Name: "Nope"})

			return asError(err)
		}, wantStatus: 401, problem: "The controller does not know this site.", advice: "unifi sites get"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := tc.call()

			var statusError *transport.StatusError
			if !errors.As(err, &statusError) || statusError.StatusCode != tc.wantStatus {
				t.Fatalf("error = %v, want a StatusError with status %d", err, tc.wantStatus)
			}

			var humaneErr interface {
				error
				Display() string
			}
			if !errors.As(err, &humaneErr) || !strings.Contains(humaneErr.Display(), tc.problem) || !strings.Contains(humaneErr.Display(), tc.advice) {
				t.Errorf("display misses %q or %q:\n%v", tc.problem, tc.advice, err)
			}
		})
	}
}

// asError converts a possibly nil humane error to a plain error without
// producing a non-nil interface around a nil value.
func asError(err interface{ Error() string }) error {
	if err == nil {
		return nil
	}

	return err.(error)
}

func TestLegacyEnvelopeErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		status  int
		body    string
		problem string
		advice  string
		code    string
	}{
		{name: "error code with status 200", status: 200, body: `{"meta":{"rc":"error","msg":"api.err.NameDuplicated"},"data":[]}`, problem: "already has an object with this name", advice: "Pick a different name", code: "api.err.NameDuplicated"},
		{name: "unknown error code", status: 200, body: `{"meta":{"rc":"error","msg":"api.err.SomethingNew"},"data":[]}`, problem: "The controller rejected the request: something new.", advice: "web interface", code: "api.err.SomethingNew"},
		{name: "error code with status 400", status: 400, body: `{"meta":{"rc":"error","msg":"api.err.InvalidObject"},"data":[]}`, problem: "rejected the object as invalid", advice: "unifi export"},
		{name: "login page instead of JSON", status: 200, body: `<html><body>Sign in</body></html>`, problem: "not the JSON", advice: "points at the UniFi Network application"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(tc.status)
				_, _ = writer.Write([]byte(tc.body))
			}))
			t.Cleanup(server.Close)

			client := unifi.New(server.URL, unifi.WithAPIKey("key"), unifi.WithRetryBackoff(time.Millisecond))
			site := api.Site{ID: "id", Name: "Default", InternalReference: "default"}

			_, err := client.ListResources(t.Context(), site, descriptor(t, resource.KindPortProfile))
			requireAdvice(t, err, tc.problem, tc.advice)

			var legacyError *unifi.LegacyError
			if got := errors.As(err, &legacyError); got != (tc.code != "") || (got && legacyError.Code != tc.code) {
				t.Errorf("errors.As(LegacyError) = %v (%+v), want code %q", got, legacyError, tc.code)
			}
		})
	}
}

func TestBareArrayAndSinglePageLists(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		body string
		want int
	}{
		{name: "bare array", body: `[{"id":"a","name":"One","internalReference":"one"},{"id":"b","name":"Two","internalReference":"two"}]`, want: 2},
		{name: "envelope without totals", body: `{"data":[{"id":"a","name":"One","internalReference":"one"}]}`, want: 1},
		{name: "empty envelope", body: `{"offset":0,"limit":200,"count":0,"totalCount":0,"data":[]}`, want: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				requests++

				_, _ = writer.Write([]byte(tc.body))
			}))
			t.Cleanup(server.Close)

			sites, err := unifi.New(server.URL).Sites(t.Context())
			if err != nil || len(sites) != tc.want || requests != 1 {
				t.Errorf("Sites() = %d sites in %d requests, %v", len(sites), requests, err)
			}
		})
	}
}
