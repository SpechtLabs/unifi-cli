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
	"encoding/json"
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

	// maxJoinExamples is how many differing pairs of the audit join are
	// logged in full.
	maxJoinExamples = 3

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

// TestAdminsFromTheUsersApplication compares the administrators the client
// reports with what the console's users application lists. On a UniFi OS
// console the client prefers that application, because the internal API of
// the Network application does not know when an administrator last signed
// in. A self-hosted server has no users application; the check then only
// says so.
func TestAdminsFromTheUsersApplication(t *testing.T) {
	connection := connect(t)

	console, onConsole := strings.CutSuffix(strings.TrimRight(os.Getenv(envURL), "/"), "/proxy/network")
	if !onConsole {
		t.Log("the address is not a UniFi OS console (no /proxy/network), so there is no users application to compare with")

		return
	}

	request, requestErr := http.NewRequestWithContext(t.Context(), http.MethodGet, console+"/proxy/users/api/v2/users", nil)
	if requestErr != nil {
		t.Fatalf("build the users request: %v", requestErr)
	}

	request.Header.Set("X-API-KEY", os.Getenv(envAPIKey))

	response, doErr := (&http.Client{Transport: connection.guard, Timeout: requestTimeout}).Do(request)
	if doErr != nil {
		t.Logf("the users application did not answer (%v); the client falls back to the internal API", doErr)

		return
	}
	defer response.Body.Close() //nolint:errcheck // nothing useful to do when closing a response body fails

	if response.StatusCode != http.StatusOK {
		t.Logf("the users application answered HTTP %d; the client falls back to the internal API", response.StatusCode)

		return
	}

	listed := struct {
		Data []map[string]any `json:"data"`
	}{}
	if decodeErr := json.NewDecoder(response.Body).Decode(&listed); decodeErr != nil {
		t.Logf("the users application's answer is not the expected {\"data\": [...]} document: %v", decodeErr)

		return
	}

	admins, adminsErr := connection.client.Admins(t.Context(), connection.site)
	if adminsErr != nil {
		t.Fatalf("list the administrators: %s", adminsErr.Display())
	}

	if len(listed.Data) != len(admins) {
		t.Logf("the users application lists %d users, the client reports %d administrators", len(listed.Data), len(admins))
	}

	withLogin := 0

	for _, admin := range admins {
		if !admin.LastLogin.IsZero() {
			withLogin++
		}
	}

	if len(admins) > 0 && withLogin == 0 {
		t.Log("no administrator carries a last sign-in time; the users application may have renamed the field")
	}

	t.Logf("%d users in the users application, %d administrators from the client, %d with a last sign-in", len(listed.Data), len(admins), withLogin)
}

// TestAuditSubjectJoin checks the assumption behind the audit view: an
// administrator's action appears in the admin stream and in the full system
// log under the same event ID, which is how the client joins the two to tell
// who did what to which object.
func TestAuditSubjectJoin(t *testing.T) {
	connection := connect(t)

	everything, everythingErr := connection.client.Events(t.Context(), connection.site, api.EventQuery{Category: api.CategoryAll, Limit: eventLimit})
	if everythingErr != nil {
		t.Fatalf("read the system log: %s", everythingErr.Display())
	}

	audit, auditErr := connection.client.Events(t.Context(), connection.site, api.EventQuery{Category: api.CategoryAdmin, Limit: eventLimit})
	if auditErr != nil {
		t.Fatalf("read the admin activity: %s", auditErr.Display())
	}

	if len(audit) == 0 {
		t.Log("the admin activity is empty; the join was not checked")

		return
	}

	byID := map[string]api.Event{}
	for _, event := range everything {
		byID[event.ID] = event
	}

	joined, withoutActor, differing := 0, 0, 0

	for _, event := range audit {
		if event.ID == "" {
			t.Errorf("an admin event has no ID (%s); the streams cannot be joined without one", event.Key)

			continue
		}

		if event.Actor == "" {
			withoutActor++
		}

		other, inBoth := byID[event.ID]
		if !inBoth {
			continue
		}

		joined++

		if other.Subject != event.Subject || other.Actor != event.Actor {
			differing++

			// The system log names the object where the admin stream names
			// the administrator; that difference is what the join is for.
			// A few examples are enough to see what a controller sends.
			if differing > maxJoinExamples {
				continue
			}

			t.Logf("event %s (%s): admin stream says subject %q actor %q, system log says subject %q actor %q",
				event.ID, event.Key, event.Subject, event.Actor, other.Subject, other.Actor)
		}
	}

	if joined == 0 {
		t.Logf("none of the %d admin events appears in the last %d system log events by ID; the controller may number the streams separately",
			len(audit), len(everything))
	}

	t.Logf("%d admin events, %d also in the system log by ID, %d of those described differently, %d without an actor",
		len(audit), joined, differing, withoutActor)
}

func TestResourceSummariesAndSingleObjects(t *testing.T) {
	connection := connect(t)

	for _, descriptor := range resource.Builtin().All() {
		t.Run(string(descriptor.Kind), func(t *testing.T) {
			summaries, summariesErr := connection.client.ListResourceSummaries(t.Context(), connection.site, descriptor)

			switch {
			case summariesErr == nil:
			case transport.IsNotFound(summariesErr):
				t.Logf("%s: not served by this controller (%s)", descriptor.Kind, summariesErr.Error())

				return
			default:
				t.Errorf("%s: the summaries cannot be listed: %s", descriptor.Kind, summariesErr.Display())

				return
			}

			full, fullErr := connection.client.ListResources(t.Context(), connection.site, descriptor)
			if fullErr != nil {
				t.Logf("%s: the summaries list (%d) but the full objects do not: %s", descriptor.Kind, len(summaries), fullErr.Error())

				return
			}

			if len(summaries) != len(full) {
				t.Logf("%s: %d summaries but %d full objects", descriptor.Kind, len(summaries), len(full))
			}

			for _, summary := range summaries {
				if summary.Metadata.Name == "" || summary.Metadata.ID == "" {
					t.Errorf("%s: a summary lacks its name or its ID (%+v); completion and name lookup need both", descriptor.Kind, summary.Metadata)
				}
			}

			if len(full) == 0 {
				t.Logf("%s: no objects; GetResource was not checked", descriptor.Kind)

				return
			}

			first := full[0]

			single, singleErr := connection.client.GetResource(t.Context(), connection.site, descriptor, first.Metadata.ID)
			if singleErr != nil {
				// Some kinds have no endpoint for one object; the client
				// then finds it in the list. Either way it must answer.
				t.Errorf("%s: the object %q (%s) is listed but cannot be read alone: %s",
					descriptor.Kind, first.Metadata.Name, first.Metadata.ID, singleErr.Display())

				return
			}

			if single.Metadata.ID != first.Metadata.ID || single.Metadata.Name != first.Metadata.Name {
				t.Logf("%s: the single object is %q (%s), the listed one %q (%s)",
					descriptor.Kind, single.Metadata.Name, single.Metadata.ID, first.Metadata.Name, first.Metadata.ID)
			}

			if len(single.Spec) < len(first.Spec) {
				t.Logf("%s: the single object has %d spec fields, the listed one %d", descriptor.Kind, len(single.Spec), len(first.Spec))
			}

			t.Logf("%s: %d summaries, %d objects, single read of %q ok", descriptor.Kind, len(summaries), len(full), first.Metadata.Name)
		})
	}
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
