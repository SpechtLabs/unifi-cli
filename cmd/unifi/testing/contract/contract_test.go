//go:build contract

// Package contract_test checks the assumptions the client makes about a real
// UniFi Network controller. The mock controller is written from documented
// and observed wire formats; this suite is what notices the day a controller
// release stops matching them.
//
// The suite only reads. It is configured through the environment and skips
// entirely unless both the address and the key are set:
//
//	UNIFI_CONTRACT_URL       root of the Network application:
//	                         https://<console>/proxy/network on a UniFi OS
//	                         console, https://<host>:8443 on a self-hosted
//	                         server
//	UNIFI_CONTRACT_API_KEY   API key of the controller
//	UNIFI_CONTRACT_INSECURE  set to 1 to skip TLS verification, for the
//	                         controller's self-signed certificate
//
// Run it with `mise run test:contract`.
package contract_test

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
	client "github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

const (
	envURL      = "UNIFI_CONTRACT_URL"
	envAPIKey   = "UNIFI_CONTRACT_API_KEY"
	envInsecure = "UNIFI_CONTRACT_INSECURE"

	// requestTimeout bounds every request to the controller.
	requestTimeout = 30 * time.Second

	// eventLimit is how many events of a stream are inspected.
	eventLimit = 200

	// maxUnresolvedShare is the share of event messages that may still
	// carry a placeholder. Controllers add event types faster than anyone
	// documents them, so a few are tolerated; most must resolve.
	maxUnresolvedShare = 0.2
)

// placeholderPattern matches a template placeholder the client failed to
// fill, such as {CLIENT} or {admin_name}.
var placeholderPattern = regexp.MustCompile(`\{[A-Za-z][A-Za-z0-9_]*\}`)

// readOnlyQueries are the endpoints the client queries with POST although
// they only read: the request body carries the query.
func readOnlyQueries() []string {
	return []string{"/system-log/", "/stat/report/", "/stat/sitedpi"}
}

// readOnlyGuard is an http.RoundTripper that lets reads through and refuses
// everything else before it reaches the controller. The suite runs against
// somebody's real network, so a write is never sent, not even by mistake.
type readOnlyGuard struct {
	next http.RoundTripper

	mutex      sync.Mutex
	violations []string
}

var _ http.RoundTripper = (*readOnlyGuard)(nil)

// RoundTrip implements http.RoundTripper.
func (guard *readOnlyGuard) RoundTrip(request *http.Request) (*http.Response, error) {
	if readOnly(request) {
		return guard.next.RoundTrip(request)
	}

	violation := request.Method + " " + request.URL.Path

	guard.mutex.Lock()
	guard.violations = append(guard.violations, violation)
	guard.mutex.Unlock()

	return nil, fmt.Errorf("the contract suite is read-only and refused to send %s", violation)
}

// Violations returns the writes the guard refused.
func (guard *readOnlyGuard) Violations() []string {
	guard.mutex.Lock()
	defer guard.mutex.Unlock()

	return append([]string{}, guard.violations...)
}

// readOnly reports whether a request cannot change the controller.
func readOnly(request *http.Request) bool {
	switch request.Method {
	case http.MethodGet, http.MethodHead:
		return true
	case http.MethodPost:
		for _, query := range readOnlyQueries() {
			if strings.Contains(request.URL.Path, query) {
				return true
			}
		}
	}

	return false
}

// controller is the connection every check shares.
type controller struct {
	client client.Client
	guard  *readOnlyGuard
	site   api.Site
}

// connect builds the guarded client, or skips the test when the suite is
// not configured.
func connect(t *testing.T) *controller {
	t.Helper()

	address, apiKey := os.Getenv(envURL), os.Getenv(envAPIKey)
	if address == "" || apiKey == "" {
		t.Skipf("the contract suite needs a real controller: set %s and %s", envURL, envAPIKey)
	}

	base := &http.Transport{
		ResponseHeaderTimeout: requestTimeout,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
	}

	if os.Getenv(envInsecure) == "1" {
		// The operator opted out of verification for a controller with its
		// factory self-signed certificate.
		base.TLSClientConfig.InsecureSkipVerify = true
	}

	guard := &readOnlyGuard{next: base}

	t.Cleanup(func() {
		base.CloseIdleConnections()

		for _, violation := range guard.Violations() {
			t.Errorf("the client tried to write during a read-only check: %s", violation)
		}
	})

	connection := &controller{
		client: unifi.New(strings.TrimRight(address, "/"),
			unifi.WithAPIKey(apiKey),
			unifi.WithHTTPClient(&http.Client{Transport: guard, Timeout: requestTimeout}),
			unifi.WithTimeout(requestTimeout),
			unifi.WithUserAgent("unifi-cli-contract-suite"),
		),
		guard: guard,
	}

	sites, sitesErr := connection.client.Sites(t.Context())
	if sitesErr != nil {
		t.Fatalf("list the sites: %s", sitesErr.Display())
	}

	if len(sites) == 0 {
		t.Fatal("the controller reports no sites; every controller has at least one")
	}

	connection.site = sites[0]

	return connection
}

func TestGuardRefusesWrites(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		method string
		path   string
		want   bool
	}{
		{name: "get", method: http.MethodGet, path: "/integration/v1/sites", want: true},
		{name: "head", method: http.MethodHead, path: "/integration/v1/info", want: true},
		{name: "system log query", method: http.MethodPost, path: "/v2/api/site/default/system-log/all", want: true},
		{name: "report query", method: http.MethodPost, path: "/api/s/default/stat/report/5minutes.site", want: true},
		{name: "application statistics query", method: http.MethodPost, path: "/api/s/default/stat/sitedpi", want: true},
		{name: "device command", method: http.MethodPost, path: "/api/s/default/cmd/devmgr", want: false},
		{name: "create", method: http.MethodPost, path: "/integration/v1/sites/abc/networks", want: false},
		{name: "update", method: http.MethodPut, path: "/api/s/default/rest/setting/mgmt/1", want: false},
		{name: "patch", method: http.MethodPatch, path: "/integration/v1/sites/abc/networks/1", want: false},
		{name: "delete", method: http.MethodDelete, path: "/integration/v1/sites/abc/networks/1", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			request, requestErr := http.NewRequestWithContext(t.Context(), tc.method, "https://controller.invalid"+tc.path, nil)
			if requestErr != nil {
				t.Fatalf("build the request: %v", requestErr)
			}

			if got := readOnly(request); got != tc.want {
				t.Errorf("readOnly(%s %s) = %t, want %t", tc.method, tc.path, got, tc.want)
			}
		})
	}
}

func TestInfo(t *testing.T) {
	connection := connect(t)

	info, infoErr := connection.client.Info(t.Context())
	if infoErr != nil {
		t.Fatalf("read the application information: %s", infoErr.Display())
	}

	if info.ApplicationVersion == "" {
		t.Error("the application version is empty")
	}

	t.Logf("UniFi Network %s", info.ApplicationVersion)
}

func TestSites(t *testing.T) {
	connection := connect(t)

	sites, sitesErr := connection.client.Sites(t.Context())
	if sitesErr != nil {
		t.Fatalf("list the sites: %s", sitesErr.Display())
	}

	for _, site := range sites {
		if site.ID == "" || site.Name == "" || site.InternalReference == "" {
			t.Errorf("site %+v lacks an ID, a name or an internal reference", site)
		}
	}

	t.Logf("%d sites; the checks use %q", len(sites), connection.site.Name)
}

func TestDevices(t *testing.T) {
	connection := connect(t)

	devices, devicesErr := connection.client.Devices(t.Context(), connection.site)
	if devicesErr != nil {
		t.Fatalf("list the devices: %s", devicesErr.Display())
	}

	if len(devices) == 0 {
		t.Log("the site has no devices; the device, port and uplink formats were not checked")
	}

	for _, device := range devices {
		if device.MAC == "" {
			t.Errorf("device %q has no MAC address", device.Name)
		}

		if device.Name == "" || device.ID == "" || device.Type == "" || device.State == "" {
			t.Errorf("device %+v lacks a name, an ID, a type or a state", device.MAC)
		}

		for _, port := range device.Ports {
			if port.Name == "" {
				t.Errorf("port %d of %q has no name; the client names unnamed ports \"Port <n>\"", port.Idx, device.Name)
			}

			if port.Idx <= 0 {
				t.Errorf("a port of %q has the number %d", device.Name, port.Idx)
			}
		}

		if device.Type == api.DeviceType("gateway") && device.Uplink != nil {
			t.Errorf("gateway %q reports the uplink %+v; a gateway's upstream is the internet, not a device",
				device.Name, *device.Uplink)
		}
	}

	t.Logf("%d devices", len(devices))
}

func TestClients(t *testing.T) {
	connection := connect(t)

	clients, clientsErr := connection.client.Clients(t.Context(), connection.site)
	if clientsErr != nil {
		t.Fatalf("list the clients: %s", clientsErr.Display())
	}

	if len(clients) == 0 {
		t.Log("the site has no clients; the client format was not checked")
	}

	for _, entry := range clients {
		if entry.ID == "" || entry.Name == "" {
			t.Errorf("client %+v lacks an ID or a name", entry.MAC)
		}

		if entry.Type == "" {
			t.Errorf("client %q has no connection type", entry.Name)
		}
	}

	t.Logf("%d clients", len(clients))
}

func TestEvents(t *testing.T) {
	connection := connect(t)

	cases := []struct {
		name     string
		category api.EventCategory
	}{
		{name: "system log", category: api.CategoryAll},
		{name: "admin activity", category: api.CategoryAdmin},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			events, eventsErr := connection.client.Events(t.Context(), connection.site,
				api.EventQuery{Category: tc.category, Limit: eventLimit})
			if eventsErr != nil {
				t.Fatalf("read the %s: %s", tc.name, eventsErr.Display())
			}

			if len(events) == 0 {
				t.Logf("the %s is empty; its format was not checked", tc.name)

				return
			}

			unresolved := 0

			for _, event := range events {
				if event.Time.IsZero() {
					t.Errorf("event %q (%s) has no time", event.ID, event.Key)
				}

				if event.Message == "" {
					t.Errorf("event %q (%s) has no message", event.ID, event.Key)
				}

				if placeholderPattern.MatchString(event.Message) {
					unresolved++

					t.Logf("unresolved placeholder in %s: %s", event.Key, event.Message)
				}
			}

			share := float64(unresolved) / float64(len(events))
			if share > maxUnresolvedShare {
				t.Errorf("%d of %d messages still carry a {PLACEHOLDER}; the client no longer understands this stream's templates",
					unresolved, len(events))
			}

			t.Logf("%d events, %d with an unresolved placeholder", len(events), unresolved)
		})
	}
}

func TestStats(t *testing.T) {
	connection := connect(t)

	stats, statsErr := connection.client.Stats(t.Context(), connection.site)
	if statsErr != nil {
		t.Fatalf("read the statistics: %s", statsErr.Display())
	}

	if len(stats.Health) == 0 {
		t.Error("the health of no subsystem was reported")
	}

	devices, devicesErr := connection.client.Devices(t.Context(), connection.site)
	if devicesErr != nil {
		t.Fatalf("list the devices: %s", devicesErr.Display())
	}

	if len(devices) == 0 {
		t.Log("the site has no devices, so it has no traffic history to check")

		return
	}

	if len(stats.Download) == 0 || len(stats.Upload) == 0 {
		t.Errorf("the traffic history is empty (%d download, %d upload points); the report query may have changed",
			len(stats.Download), len(stats.Upload))
	}

	if len(stats.ClientCount) == 0 {
		t.Error("the client count history is empty")
	}

	t.Logf("%d subsystems, %d WANs, %d traffic points", len(stats.Health), len(stats.WANs), len(stats.Download))
}

func TestAdmins(t *testing.T) {
	connection := connect(t)

	admins, adminsErr := connection.client.Admins(t.Context(), connection.site)
	if adminsErr != nil {
		t.Fatalf("list the administrators: %s", adminsErr.Display())
	}

	if len(admins) == 0 {
		t.Error("no administrator was reported, although one created the API key")
	}

	for _, admin := range admins {
		if admin.Name == "" {
			t.Errorf("administrator %+v has no name", admin.ID)
		}
	}

	t.Logf("%d administrators", len(admins))
}

func TestListResources(t *testing.T) {
	connection := connect(t)

	for _, descriptor := range resource.Builtin().All() {
		t.Run(string(descriptor.Kind), func(t *testing.T) {
			manifests, listErr := connection.client.ListResources(t.Context(), connection.site, descriptor)

			switch {
			case listErr == nil:
				t.Logf("%s: %d objects", descriptor.Kind, len(manifests))
			case transport.IsNotFound(listErr):
				// A controller version that does not serve the kind
				// answers 404; the client must turn that into advice.
				if len(listErr.Advice()) == 0 {
					t.Errorf("%s: the controller does not serve the kind, and the error carries no advice: %s",
						descriptor.Kind, listErr.Error())
				}

				t.Logf("%s: not served by this controller (%s)", descriptor.Kind, listErr.Error())
			default:
				t.Errorf("%s: %s", descriptor.Kind, listErr.Display())
			}

			for _, manifest := range manifests {
				if manifest.Kind != descriptor.Kind {
					t.Errorf("%s: an object has the kind %q", descriptor.Kind, manifest.Kind)
				}

				if manifest.Metadata.Name == "" {
					t.Errorf("%s: the object %q has no name", descriptor.Kind, manifest.Metadata.ID)
				}
			}
		})
	}
}
