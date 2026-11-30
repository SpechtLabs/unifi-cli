package mockcontroller_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

const (
	root      = mockcontroller.PathPrefix
	legacy    = root + "/api/s/default"
	coreMAC   = "02:15:6d:00:01:02"
	officeMAC = "02:15:6d:00:01:03"
)

// harness is a mock controller behind an HTTP test server.
type harness struct {
	t      *testing.T
	mock   *mockcontroller.Server
	server *httptest.Server
}

func newHarness(t *testing.T, setters ...mockcontroller.Option) *harness {
	t.Helper()

	mock := mockcontroller.New(append([]mockcontroller.Option{mockcontroller.WithDeterministic()}, setters...)...)
	server := httptest.NewServer(mock)
	t.Cleanup(server.Close)

	return &harness{t: t, mock: mock, server: server}
}

// call sends a request and returns the status and the body.
func (harness *harness) call(method, path, key string, body any) (int, []byte) {
	harness.t.Helper()

	var reader io.Reader

	if body != nil {
		payload, marshalErr := json.Marshal(body)
		if marshalErr != nil {
			harness.t.Fatal(marshalErr)
		}

		reader = bytes.NewReader(payload)
	}

	request, requestErr := http.NewRequestWithContext(harness.t.Context(), method, harness.server.URL+path, reader)
	if requestErr != nil {
		harness.t.Fatal(requestErr)
	}

	if key != "" {
		request.Header.Set("X-API-KEY", key)
	}

	response, doErr := harness.server.Client().Do(request)
	if doErr != nil {
		harness.t.Fatal(doErr)
	}
	defer response.Body.Close() //nolint:errcheck // test cleanup

	payload, readErr := io.ReadAll(response.Body)
	if readErr != nil {
		harness.t.Fatal(readErr)
	}

	return response.StatusCode, payload
}

// admin sends a request with the full-access key and requires a 2xx status.
func (harness *harness) admin(method, path string, body any) []byte {
	harness.t.Helper()

	status, payload := harness.call(method, path, mockcontroller.DefaultAPIKey, body)
	if status < 200 || status > 299 {
		harness.t.Fatalf("%s %s = %d: %s", method, path, status, payload)
	}

	return payload
}

// data decodes the "data" array of a list response of any family.
func (harness *harness) data(method, path string, body any) []map[string]any {
	harness.t.Helper()

	payload := harness.admin(method, path, body)

	var bare []map[string]any
	if json.Unmarshal(payload, &bare) == nil {
		return bare
	}

	var envelope struct {
		Data []map[string]any `json:"data"`
	}
	if unmarshalErr := json.Unmarshal(payload, &envelope); unmarshalErr != nil {
		harness.t.Fatalf("decoding %s: %v: %s", path, unmarshalErr, payload)
	}

	return envelope.Data
}

func (harness *harness) siteID(name string) string {
	harness.t.Helper()

	for _, site := range harness.data(http.MethodGet, root+"/integration/v1/sites", nil) {
		if site["name"] == name {
			return site["id"].(string)
		}
	}

	harness.t.Fatalf("site %q not found", name)

	return ""
}

func (harness *harness) legacyDevice(mac string) map[string]any {
	harness.t.Helper()

	for _, device := range harness.data(http.MethodGet, legacy+"/stat/device", nil) {
		if device["mac"] == mac {
			return device
		}
	}

	harness.t.Fatalf("device %q not found", mac)

	return nil
}

func portOf(t *testing.T, device map[string]any, idx float64) map[string]any {
	t.Helper()

	for _, raw := range device["port_table"].([]any) {
		if port := raw.(map[string]any); port["port_idx"] == idx {
			return port
		}
	}

	t.Fatalf("port %v not found", idx)

	return nil
}

func find(items []map[string]any, field string, value any) map[string]any {
	for _, item := range items {
		if item[field] == value {
			return item
		}
	}

	return nil
}

func TestAuthentication(t *testing.T) {
	t.Parallel()

	harness := newHarness(t, mockcontroller.WithAPIKey("owner-key"), mockcontroller.WithReadOnlyAPIKey("viewer-key"))
	restart := map[string]any{"cmd": "restart", "mac": coreMAC}
	report := map[string]any{"attrs": []string{"num_sta", "time"}}

	cases := []struct {
		name   string
		method string
		path   string
		key    string
		body   any
		want   int
	}{
		{name: "status needs no key", method: http.MethodGet, path: "/status", want: 200},
		{name: "status below the network root needs no key", method: http.MethodGet, path: root + "/status", want: 200},
		{name: "missing key", method: http.MethodGet, path: root + "/integration/v1/sites", want: 401},
		{name: "wrong key", method: http.MethodGet, path: root + "/integration/v1/sites", key: "nope", want: 401},
		{name: "default key is replaced", method: http.MethodGet, path: root + "/integration/v1/sites", key: mockcontroller.DefaultAPIKey, want: 401},
		{name: "owner reads", method: http.MethodGet, path: root + "/integration/v1/info", key: "owner-key", want: 200},
		{name: "viewer reads official", method: http.MethodGet, path: root + "/integration/v1/sites", key: "viewer-key", want: 200},
		{name: "viewer reads legacy", method: http.MethodGet, path: legacy + "/stat/device", key: "viewer-key", want: 200},
		{name: "viewer reads reports via POST", method: http.MethodPost, path: legacy + "/stat/report/5minutes.site", key: "viewer-key", body: report, want: 200},
		{name: "viewer reads the system log via POST", method: http.MethodPost, path: root + "/v2/api/site/default/system-log/all", key: "viewer-key", body: map[string]any{}, want: 200},
		{name: "viewer cannot run commands", method: http.MethodPost, path: legacy + "/cmd/devmgr", key: "viewer-key", body: restart, want: 403},
		{name: "viewer cannot create", method: http.MethodPost, path: legacy + "/rest/portconf", key: "viewer-key", body: map[string]any{"name": "x"}, want: 403},
		{name: "viewer cannot change settings", method: http.MethodPut, path: legacy + "/rest/setting/mgmt", key: "viewer-key", body: map[string]any{"led_enabled": false}, want: 403},
		{name: "viewer cannot delete v2", method: http.MethodDelete, path: root + "/v2/api/site/default/trafficrules/x", key: "viewer-key", want: 403},
		{name: "owner runs commands", method: http.MethodPost, path: legacy + "/cmd/devmgr", key: "owner-key", body: restart, want: 200},
		{name: "unknown path", method: http.MethodGet, path: root + "/nope", key: "owner-key", want: 404},
		{name: "outside the network application", method: http.MethodGet, path: "/elsewhere", key: "owner-key", want: 404},
		{name: "unknown site", method: http.MethodGet, path: root + "/api/s/nope/stat/device", key: "owner-key", want: 401},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, payload := harness.call(tc.method, tc.path, tc.key, tc.body)
			if status != tc.want {
				t.Errorf("status = %d, want %d: %s", status, tc.want, payload)
			}

			if !json.Valid(payload) {
				t.Errorf("body is not JSON: %s", payload)
			}
		})
	}
}

func TestPagination(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	devices := root + "/integration/v1/sites/" + harness.siteID(mockcontroller.DefaultSiteName) + "/devices"

	cases := []struct {
		name      string
		query     string
		wantCount float64
		wantLimit float64
	}{
		{name: "default limit", query: "", wantCount: 9, wantLimit: 25},
		{name: "first page", query: "?limit=4", wantCount: 4, wantLimit: 4},
		{name: "second page", query: "?limit=4&offset=4", wantCount: 4, wantLimit: 4},
		{name: "last page", query: "?limit=4&offset=8", wantCount: 1, wantLimit: 4},
		{name: "past the end", query: "?limit=4&offset=40", wantCount: 0, wantLimit: 4},
		{name: "limit is capped", query: "?limit=5000", wantCount: 9, wantLimit: 200},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var page map[string]any
			if unmarshalErr := json.Unmarshal(harness.admin(http.MethodGet, devices+tc.query, nil), &page); unmarshalErr != nil {
				t.Fatal(unmarshalErr)
			}

			if page["count"] != tc.wantCount || page["limit"] != tc.wantLimit || page["totalCount"] != float64(9) {
				t.Errorf("page = count %v limit %v total %v", page["count"], page["limit"], page["totalCount"])
			}

			if got := len(page["data"].([]any)); got != int(tc.wantCount) {
				t.Errorf("len(data) = %d, want %v", got, tc.wantCount)
			}
		})
	}
}

// collectionURL is where a kind lives on the default site.
func collectionURL(harness *harness, descriptor resource.Descriptor) string {
	switch descriptor.Family {
	case resource.FamilyLegacy:
		return legacy + "/" + descriptor.Path
	case resource.FamilyV2:
		return root + "/v2/api/site/default/" + descriptor.Path
	default:
		return root + "/integration/v1/sites/" + harness.siteID(mockcontroller.DefaultSiteName) + "/" + descriptor.Path
	}
}

// sharesNames reports whether a kind's objects may share a name, as on a
// real controller.
func sharesNames(descriptor resource.Descriptor) bool {
	return descriptor.Family == resource.FamilyIntegration &&
		slices.Contains([]string{"firewall/policies", "dns/policies", "hotspot/vouchers"}, descriptor.Path)
}

// object reads one object in full. The official API lists summaries, so its
// objects are read through the item endpoint.
func (harness *harness) object(descriptor resource.Descriptor, collection, id string) map[string]any {
	harness.t.Helper()

	if descriptor.Family != resource.FamilyIntegration {
		return find(harness.data(http.MethodGet, collection, nil), descriptor.IDField, id)
	}

	var full map[string]any
	if unmarshalErr := json.Unmarshal(harness.admin(http.MethodGet, collection+"/"+id, nil), &full); unmarshalErr != nil {
		harness.t.Fatal(unmarshalErr)
	}

	return full
}

func matches(item map[string]any, filter map[string]string) bool {
	for field, want := range filter {
		if fmt.Sprint(item[field]) != want {
			return false
		}
	}

	return true
}

func TestResourceCRUD(t *testing.T) {
	t.Parallel()

	for _, descriptor := range resource.Builtin().All() {
		if descriptor.Singleton {
			continue
		}

		t.Run(string(descriptor.Kind), func(t *testing.T) {
			t.Parallel()

			harness := newHarness(t)
			collection := collectionURL(harness, descriptor)
			name := "crud-" + strings.ToLower(string(descriptor.Kind))

			seeded := 0

			for _, item := range harness.data(http.MethodGet, collection, nil) {
				if matches(item, descriptor.Filter) {
					seeded++
				}
			}

			if seeded == 0 {
				t.Errorf("the fixture has no %s", descriptor.Plural)
			}

			body := map[string]any{descriptor.NameField: name, "note": "first"}
			if descriptor.Family == resource.FamilyIntegration {
				maps.Copy(body, mockcontroller.SampleSpec(descriptor.Path))
			}

			for field, value := range descriptor.Filter {
				body[field] = value
			}

			status, payload := harness.call(http.MethodPost, collection, mockcontroller.DefaultAPIKey, body)
			if status != 200 && status != 201 {
				t.Fatalf("create = %d: %s", status, payload)
			}

			created := find(harness.data(http.MethodGet, collection, nil), descriptor.NameField, name)
			if created == nil {
				t.Fatalf("created object is not listed")
			}

			id, _ := created[descriptor.IDField].(string)
			if id == "" {
				t.Fatalf("created object has no %s: %v", descriptor.IDField, created)
			}

			if !sharesNames(descriptor) {
				if status, _ := harness.call(http.MethodPost, collection, mockcontroller.DefaultAPIKey, body); status != 400 {
					t.Errorf("duplicate create = %d, want 400", status)
				}
			}

			if status, _ := harness.call(http.MethodPost, collection, mockcontroller.DefaultAPIKey, map[string]any{"note": "nameless"}); status != 400 {
				t.Errorf("nameless create = %d, want 400", status)
			}

			body["note"] = "second"
			harness.admin(http.MethodPut, collection+"/"+id, body)

			updated := harness.object(descriptor, collection, id)
			if updated == nil || updated["note"] != "second" {
				t.Errorf("update is not visible: %v", updated)
			}

			if status, _ := harness.call(http.MethodPut, collection+"/missing", mockcontroller.DefaultAPIKey, body); status != 404 {
				t.Errorf("update of unknown id = %d, want 404", status)
			}

			harness.admin(http.MethodDelete, collection+"/"+id, nil)

			if find(harness.data(http.MethodGet, collection, nil), descriptor.IDField, id) != nil {
				t.Errorf("deleted object is still listed")
			}

			if status, _ := harness.call(http.MethodDelete, collection+"/"+id, mockcontroller.DefaultAPIKey, nil); status != 404 {
				t.Errorf("second delete = %d, want 404", status)
			}
		})
	}
}

func TestOfficialSummariesAndDetails(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	official := root + "/integration/v1/sites/" + harness.siteID(mockcontroller.DefaultSiteName)

	cases := []struct {
		name        string
		path        string
		item        string
		listHas     []string
		listLacks   []string
		detailHas   []string
		detailLacks []string
	}{
		{
			name: "network", path: "/networks", item: "Trusted",
			listHas:   []string{"management", "id", "name", "enabled", "vlanId", "metadata", "zoneId", "default"},
			listLacks: []string{"ipv4Configuration", "internetAccessEnabled", "mdnsForwardingEnabled", "cellularBackupEnabled"},
			detailHas: []string{"ipv4Configuration", "internetAccessEnabled", "mdnsForwardingEnabled", "cellularBackupEnabled", "zoneId", "vlanId"},
		},
		{
			name: "wifi broadcast", path: "/wifi/broadcasts", item: "Nordlicht",
			listHas:   []string{"type", "id", "name", "enabled", "metadata", "network", "securityConfiguration", "broadcastingFrequenciesGHz"},
			listLacks: []string{"hideName", "clientIsolationEnabled", "bandSteeringEnabled"},
			detailHas: []string{"hideName", "clientIsolationEnabled", "bandSteeringEnabled", "securityConfiguration"},
		},
		{
			name: "firewall policy", path: "/firewall/policies", item: "Block IoT to Internal",
			listHas:   []string{"id", "enabled", "name", "index", "action", "source", "destination", "ipProtocolScope", "reportFlowEnabled", "metadata"},
			listLacks: []string{"description", "loggingEnabled"},
			detailHas: []string{"description", "loggingEnabled"},
		},
		{
			name: "dns policy", path: "/dns/policies", item: "",
			listHas: []string{"type", "id", "enabled", "metadata", "domain", "ttlSeconds"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			list := harness.data(http.MethodGet, official+tc.path+"?limit=200", nil)

			summary := list[0]
			if tc.item != "" {
				summary = find(list, "name", tc.item)
			}

			var detail map[string]any
			if unmarshalErr := json.Unmarshal(harness.admin(http.MethodGet, official+tc.path+"/"+summary["id"].(string), nil), &detail); unmarshalErr != nil {
				t.Fatal(unmarshalErr)
			}

			for _, field := range tc.listHas {
				if _, present := summary[field]; !present {
					t.Errorf("list item lacks %q: %v", field, summary)
				}
			}

			for _, field := range tc.listLacks {
				if _, present := summary[field]; present {
					t.Errorf("list item has %q, which only the item endpoint returns", field)
				}
			}

			for _, field := range append(tc.detailHas, tc.listHas...) {
				if _, present := detail[field]; !present {
					t.Errorf("item lacks %q: %v", field, detail)
				}
			}
		})
	}

	t.Run("a network has an address and a prefix, not a subnet", func(t *testing.T) {
		trusted := find(harness.data(http.MethodGet, official+"/networks", nil), "name", "Trusted")

		var detail map[string]any
		if unmarshalErr := json.Unmarshal(harness.admin(http.MethodGet, official+"/networks/"+trusted["id"].(string), nil), &detail); unmarshalErr != nil {
			t.Fatal(unmarshalErr)
		}

		ipv4 := detail["ipv4Configuration"].(map[string]any)
		dhcp := ipv4["dhcpConfiguration"].(map[string]any)

		if ipv4["hostIpAddress"] != "192.168.10.1" || ipv4["prefixLength"] != float64(24) || ipv4["subnet"] != nil ||
			dhcp["mode"] != "SERVER" || dhcp["pingConflictDetectionEnabled"] != true || dhcp["leaseTimeSeconds"] != float64(86400) ||
			dhcp["ipAddressRange"].(map[string]any)["start"] != "192.168.10.100" || dhcp["domainName"] != "home.arpa" {
			t.Errorf("ipv4Configuration = %v", ipv4)
		}

		if metadata := trusted["metadata"].(map[string]any); metadata["origin"] != "USER_DEFINED" || metadata["configurable"] != true {
			t.Errorf("metadata = %v", metadata)
		}
	})

	t.Run("nested summary fields are trimmed", func(t *testing.T) {
		wifi := find(harness.data(http.MethodGet, official+"/wifi/broadcasts", nil), "name", "Nordlicht")
		security := wifi["securityConfiguration"].(map[string]any)

		if len(security) != 1 || security["type"] != "WPA3_PERSONAL" {
			t.Errorf("securityConfiguration = %v, want only its type", security)
		}
	})

	t.Run("names are shared like on a real controller", func(t *testing.T) {
		policies := harness.data(http.MethodGet, official+"/firewall/policies?limit=200", nil)
		records := harness.data(http.MethodGet, official+"/dns/policies?limit=200", nil)

		if count(policies, "name", "Allow All Traffic") != 3 || count(policies, "name", "Block All Traffic") != 2 || count(records, "domain", "nas.home.arpa") != 2 {
			t.Fatalf("policies %d/%d, records %d", count(policies, "name", "Allow All Traffic"), count(policies, "name", "Block All Traffic"), count(records, "domain", "nas.home.arpa"))
		}

		ids := map[any]bool{}
		for _, policy := range policies {
			ids[policy["id"]] = true
		}

		if len(ids) != len(policies) {
			t.Errorf("%d policies share %d identifiers", len(policies), len(ids))
		}
	})

	t.Run("objects managed by the controller cannot be changed", func(t *testing.T) {
		policies := harness.data(http.MethodGet, official+"/firewall/policies?limit=200", nil)
		builtin := find(policies, "name", "Allow All Traffic")
		own := find(policies, "name", "Block IoT to Internal")

		if metadata := builtin["metadata"].(map[string]any); metadata["origin"] != "SYSTEM_DEFINED" || metadata["configurable"] != false {
			t.Fatalf("metadata = %v", metadata)
		}

		managed := official + "/firewall/policies/" + builtin["id"].(string)
		body := map[string]any{"name": "Allow All Traffic", "enabled": false}

		for _, method := range []string{http.MethodPut, http.MethodDelete} {
			if status, payload := harness.call(method, managed, mockcontroller.DefaultAPIKey, body); status != 400 {
				t.Errorf("%s on a managed policy = %d, want 400: %s", method, status, payload)
			}
		}

		update := mockcontroller.SampleSpec("firewall/policies")
		update["name"], update["enabled"] = "Block IoT to Internal", false
		harness.admin(http.MethodPut, official+"/firewall/policies/"+own["id"].(string), update)

		if len(harness.data(http.MethodGet, official+"/firewall/policies?limit=200", nil)) != len(policies) {
			t.Errorf("the number of policies changed")
		}
	})
}

func TestSettings(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	settings := harness.data(http.MethodGet, legacy+"/rest/setting", nil)

	for _, key := range []string{"mgmt", "super_mgmt", "ips", "auto_speedtest", "connectivity", "country", "locale", "ntp", "usg", "dpi", "guest_access", "radius", "global_ap", "teleport", "magic_site_to_site_vpn", "shadow_mode"} {
		if find(settings, "key", key) == nil {
			t.Errorf("setting %q is missing", key)
		}
	}

	mgmt := find(settings, "key", "mgmt")
	id := mgmt["_id"].(string)

	cases := []struct {
		name   string
		method string
		path   string
		want   int
	}{
		{name: "update by key and id", method: http.MethodPut, path: "/rest/setting/mgmt/" + id, want: 200},
		{name: "update by key", method: http.MethodPut, path: "/rest/setting/mgmt", want: 200},
		{name: "wrong id", method: http.MethodPut, path: "/rest/setting/mgmt/nope", want: 404},
		{name: "unknown key", method: http.MethodPut, path: "/rest/setting/nope", want: 404},
		{name: "settings cannot be created", method: http.MethodPost, path: "/rest/setting", want: 400},
		{name: "settings cannot be deleted", method: http.MethodDelete, path: "/rest/setting/mgmt/" + id, want: 400},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, payload := harness.call(tc.method, legacy+tc.path, mockcontroller.DefaultAPIKey, map[string]any{"auto_upgrade_hour": 5})
			if status != tc.want {
				t.Errorf("status = %d, want %d: %s", status, tc.want, payload)
			}
		})
	}

	after := find(harness.data(http.MethodGet, legacy+"/rest/setting/mgmt", nil), "key", "mgmt")
	if after["auto_upgrade_hour"] != float64(5) || after["auto_upgrade"] != true || after["_id"] != id {
		t.Errorf("setting after update = %v", after)
	}
}

func TestPortOverridesPersist(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	before := harness.legacyDevice(coreMAC)
	overrides := before["port_overrides"].([]any)

	if len(overrides) < 15 {
		t.Fatalf("the core switch has %d overrides, want the named ports", len(overrides))
	}

	if port := portOf(t, before, 9); port["name"] != "Camera Front Door" || port["poe_power"] != "4.12" || port["enable"] != true {
		t.Fatalf("port 9 before = %v", port)
	}

	for _, raw := range overrides {
		override := raw.(map[string]any)

		switch override["port_idx"] {
		case float64(9):
			override["name"] = "Camera Porch"
			override["poe_mode"] = "off"
		case float64(10):
			override["forward"] = "disabled"
		}
	}

	path := legacy + "/rest/device/" + before["_id"].(string)
	harness.admin(http.MethodPut, path, map[string]any{"port_overrides": append(overrides, map[string]any{"port_idx": 8, "name": "Spare Desk"})})

	after := harness.legacyDevice(coreMAC)

	cases := []struct {
		name  string
		idx   float64
		field string
		want  any
	}{
		{name: "renamed", idx: 9, field: "name", want: "Camera Porch"},
		{name: "poe mode", idx: 9, field: "poe_mode", want: "off"},
		{name: "poe power drops", idx: 9, field: "poe_power", want: "0.00"},
		{name: "disabled", idx: 10, field: "enable", want: false},
		{name: "disabled port has no link", idx: 10, field: "up", want: false},
		{name: "new override", idx: 8, field: "name", want: "Spare Desk"},
		{name: "untouched override is kept", idx: 17, field: "name", want: "AP Living Room"},
		{name: "port without override keeps factory name", idx: 14, field: "name", want: "Port 14"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := portOf(t, after, tc.idx)[tc.field]; got != tc.want {
				t.Errorf("port %v %s = %v, want %v", tc.idx, tc.field, got, tc.want)
			}
		})
	}

	t.Run("the override list is replaced as a whole", func(t *testing.T) {
		harness.admin(http.MethodPut, path, map[string]any{"port_overrides": []any{map[string]any{"port_idx": 1, "name": "Only One"}}})

		reset := harness.legacyDevice(coreMAC)
		if got := portOf(t, reset, 17)["name"]; got != "Port 17" {
			t.Errorf("port 17 name = %v, want the factory name", got)
		}

		if got := portOf(t, reset, 1)["name"]; got != "Only One" {
			t.Errorf("port 1 name = %v", got)
		}
	})

	t.Run("unknown port is rejected", func(t *testing.T) {
		status, _ := harness.call(http.MethodPut, path, mockcontroller.DefaultAPIKey, map[string]any{"port_overrides": []any{map[string]any{"port_idx": 99}}})
		if status != 400 {
			t.Errorf("status = %d, want 400", status)
		}
	})
}

func TestActions(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	siteID := harness.siteID(mockcontroller.DefaultSiteName)
	official := root + "/integration/v1/sites/" + siteID
	devices := harness.data(http.MethodGet, official+"/devices?limit=200", nil)
	office := find(devices, "name", "Office Switch")["id"].(string)
	pending := find(devices, "state", "PENDING_ADOPTION")
	pendingMAC := strings.ToLower(pending["macAddress"].(string))
	stations := harness.data(http.MethodGet, legacy+"/stat/sta", nil)
	kindle := find(stations, "name", "Kindle")["mac"].(string)
	vacuum := find(stations, "name", "Vacuum")["mac"].(string)

	cases := []struct {
		name   string
		path   string
		body   map[string]any
		want   int
		verify func(t *testing.T)
	}{
		{
			name: "official restart resets uptime", path: official + "/devices/" + office + "/actions", body: map[string]any{"action": "RESTART"}, want: 200,
			verify: func(t *testing.T) {
				if uptime := harness.legacyDevice(officeMAC)["uptime"]; uptime != float64(5) {
					t.Errorf("uptime = %v, want the 5 s of a device that just came back", uptime)
				}
			},
		},
		{name: "unknown official action", path: official + "/devices/" + office + "/actions", body: map[string]any{"action": "EXPLODE"}, want: 400},
		{name: "official power cycle", path: official + "/devices/" + office + "/interfaces/ports/2/actions", body: map[string]any{"action": "POWER_CYCLE"}, want: 200},
		{name: "power cycle of a port without PoE", path: official + "/devices/" + office + "/interfaces/ports/9/actions", body: map[string]any{"action": "POWER_CYCLE"}, want: 400},
		{name: "power cycle of an unknown port", path: official + "/devices/" + office + "/interfaces/ports/77/actions", body: map[string]any{"action": "POWER_CYCLE"}, want: 404},
		{name: "legacy power cycle", path: legacy + "/cmd/devmgr", body: map[string]any{"cmd": "power-cycle", "mac": coreMAC, "port_idx": 9}, want: 200},
		{name: "legacy power cycle without PoE", path: legacy + "/cmd/devmgr", body: map[string]any{"cmd": "power-cycle", "mac": coreMAC, "port_idx": 26}, want: 400},
		{
			name: "upgrade installs the new firmware", path: legacy + "/cmd/devmgr", body: map[string]any{"cmd": "upgrade", "mac": officeMAC}, want: 200,
			verify: func(t *testing.T) {
				device := harness.legacyDevice(officeMAC)
				if device["version"] != "2.1.8" || device["upgradable"] != false {
					t.Errorf("version = %v upgradable = %v", device["version"], device["upgradable"])
				}
			},
		},
		{
			name: "adopt brings a pending device online", path: legacy + "/cmd/devmgr", body: map[string]any{"cmd": "adopt", "mac": pendingMAC}, want: 200,
			verify: func(t *testing.T) {
				if state := harness.legacyDevice(pendingMAC)["state"]; state != float64(1) {
					t.Errorf("state = %v, want 1", state)
				}
			},
		},
		{
			name: "locate", path: legacy + "/cmd/devmgr", body: map[string]any{"cmd": "set-locate", "mac": coreMAC}, want: 200,
			verify: func(t *testing.T) {
				if locating := harness.legacyDevice(coreMAC)["locating"]; locating != true {
					t.Errorf("locating = %v", locating)
				}
			},
		},
		{name: "unknown device", path: legacy + "/cmd/devmgr", body: map[string]any{"cmd": "restart", "mac": "02:00:00:00:00:00"}, want: 400},
		{name: "unknown command", path: legacy + "/cmd/devmgr", body: map[string]any{"cmd": "dance", "mac": coreMAC}, want: 400},
		{
			name: "block disconnects and marks the client", path: legacy + "/cmd/stamgr", body: map[string]any{"cmd": "block-sta", "mac": kindle}, want: 200,
			verify: func(t *testing.T) {
				if find(harness.data(http.MethodGet, legacy+"/stat/sta", nil), "mac", kindle) != nil {
					t.Errorf("blocked client is still connected")
				}

				record := find(harness.data(http.MethodGet, legacy+"/rest/user", nil), "mac", kindle)
				if record == nil || record["blocked"] != true {
					t.Errorf("known client record = %v", record)
				}
			},
		},
		{
			name: "unblock reconnects the client", path: legacy + "/cmd/stamgr", body: map[string]any{"cmd": "unblock-sta", "mac": kindle}, want: 200,
			verify: func(t *testing.T) {
				station := find(harness.data(http.MethodGet, legacy+"/stat/sta", nil), "mac", kindle)
				if station == nil || station["blocked"] != false {
					t.Errorf("station = %v", station)
				}
			},
		},
		{name: "reconnect", path: legacy + "/cmd/stamgr", body: map[string]any{"cmd": "kick-sta", "mac": kindle}, want: 200},
		{
			name: "forget removes the client", path: legacy + "/cmd/stamgr", body: map[string]any{"cmd": "forget-sta", "macs": []string{vacuum}}, want: 200,
			verify: func(t *testing.T) {
				if find(harness.data(http.MethodGet, legacy+"/stat/sta", nil), "mac", vacuum) != nil {
					t.Errorf("forgotten client is still listed")
				}
			},
		},
		{name: "unknown client", path: legacy + "/cmd/stamgr", body: map[string]any{"cmd": "block-sta", "mac": "02:00:00:00:00:00"}, want: 400},
		{
			name: "forget removes the device", path: legacy + "/cmd/sitemgr", body: map[string]any{"cmd": "delete-device", "mac": pendingMAC}, want: 200,
			verify: func(t *testing.T) {
				if find(harness.data(http.MethodGet, legacy+"/stat/device", nil), "mac", pendingMAC) != nil {
					t.Errorf("forgotten device is still listed")
				}
			},
		},
	}

	// The cases build on each other (block, then unblock), so they run in
	// order and are not parallel.
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, payload := harness.call(http.MethodPost, tc.path, mockcontroller.DefaultAPIKey, tc.body)
			if status != tc.want {
				t.Fatalf("status = %d, want %d: %s", status, tc.want, payload)
			}

			if tc.verify != nil {
				tc.verify(t)
			}
		})
	}

	t.Run("actions are recorded", func(t *testing.T) {
		recorded := harness.mock.Actions()
		want := []string{"restart", "power-cycle", "power-cycle", "upgrade", "adopt", "set-locate", "block-sta", "unblock-sta", "kick-sta", "forget-sta", "delete-device"}

		if len(recorded) != len(want) {
			t.Fatalf("recorded %d actions, want %d: %+v", len(recorded), len(want), recorded)
		}

		for index, action := range recorded {
			if action.Command != want[index] || action.Site != mockcontroller.DefaultSiteRef || action.Admin != "admin" {
				t.Errorf("action %d = %+v, want command %q", index, action, want[index])
			}
		}

		if recorded[1].PortIdx != 2 || recorded[1].MAC != officeMAC {
			t.Errorf("power cycle = %+v", recorded[1])
		}
	})

	t.Run("a restart is logged for the device and audited", func(t *testing.T) {
		log := harness.data(http.MethodPost, root+"/v2/api/site/default/system-log/all", map[string]any{"pageSize": 1000})
		device := find(log, "message_raw", "{DEVICE} was restarted by {ADMIN}.")
		audit := find(log, "message_raw", "{ADMIN} restarted {DEVICE}.")

		if device == nil || device["category"] != "UNIFI_DEVICES" || device["severity"] != "LOW" {
			t.Errorf("device event = %v", device)
		}

		if audit == nil || audit["category"] != "AUDIT" {
			t.Fatalf("audit event = %v", audit)
		}

		parameters := audit["parameters"].(map[string]any)
		if parameters["ADMIN"].(map[string]any)["name"] != "admin" || parameters["DEVICE"].(map[string]any)["name"] != "Office Switch" {
			t.Errorf("audit parameters = %v", parameters)
		}
	})
}

func TestSystemLog(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	path := root + "/v2/api/site/default/system-log/all"
	now := mockcontroller.DemoTime()

	cases := []struct {
		name string
		body map[string]any
		want func(entries []map[string]any) bool
	}{
		{name: "the fixture has about sixty events", body: map[string]any{"pageSize": 1000}, want: func(entries []map[string]any) bool { return len(entries) >= 60 }},
		{name: "page size", body: map[string]any{"pageSize": 7}, want: func(entries []map[string]any) bool { return len(entries) == 7 }},
		{name: "second page differs", body: map[string]any{"pageSize": 7, "pageNumber": 1}, want: func(entries []map[string]any) bool {
			return len(entries) == 7 && entries[0]["key"] != "EVT_WU_Connected"
		}},
		{name: "category", body: map[string]any{"pageSize": 1000, "categories": []string{"SECURITY"}}, want: func(entries []map[string]any) bool {
			return len(entries) >= 8 && len(entries) == count(entries, "category", "SECURITY") && count(entries, "severity", "HIGH") >= 3
		}},
		{name: "two categories", body: map[string]any{"pageSize": 1000, "categories": []string{"ADMIN", "UPDATE"}}, want: func(entries []map[string]any) bool {
			return count(entries, "category", "AUDIT") > 5 && count(entries, "category", "UPDATES") > 5 && count(entries, "category", "CLIENT_DEVICES") == 0
		}},
		{name: "since an hour ago", body: map[string]any{"pageSize": 1000, "timestampFrom": now.Add(-time.Hour).UnixMilli()}, want: func(entries []map[string]any) bool {
			return len(entries) == 8
		}},
		{name: "until a day ago", body: map[string]any{"pageSize": 1000, "timestampTo": now.Add(-24 * time.Hour).UnixMilli()}, want: func(entries []map[string]any) bool {
			return len(entries) == 23
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entries := harness.data(http.MethodPost, path, tc.body)
			if !tc.want(entries) {
				t.Errorf("unexpected result: %d entries, first %v", len(entries), first(entries))
			}

			for index := 1; index < len(entries); index++ {
				if entries[index]["timestamp"].(float64) > entries[index-1]["timestamp"].(float64) {
					t.Fatalf("entries are not sorted newest first at %d", index)
				}
			}
		})
	}

	t.Run("every category is present", func(t *testing.T) {
		entries := harness.data(http.MethodPost, path, map[string]any{"pageSize": 1000})
		for category, minimum := range map[string]int{
			"UNIFI_DEVICES": 5, "UNIFI_ETHERNET_PORTS": 2, "CLIENT_DEVICES": 5, "SECURITY": 5, "AUDIT": 5, "UPDATES": 5, "INTERNET_AND_WAN": 3, "SYSTEM": 2,
		} {
			if count(entries, "category", category) < minimum {
				t.Errorf("category %s has %d events, want at least %d", category, count(entries, "category", category), minimum)
			}
		}
	})

	t.Run("entries have the shape of the real system log", func(t *testing.T) {
		entry := harness.data(http.MethodPost, path, map[string]any{"pageSize": 1})[0]

		if entry["message_raw"] != "{CLIENT} connected to Nordlicht on {DEVICE} (5 GHz)." || entry["title_raw"] != "WU Connected" ||
			entry["category"] != "CLIENT_DEVICES" || entry["subcategory"] == "" || entry["severity"] != "LOW" || entry["message"] != nil {
			t.Errorf("entry = %v", entry)
		}

		parameters := entry["parameters"].(map[string]any)
		if parameters["CLIENT"].(map[string]any)["name"] != "iPad Air" || parameters["CLIENT"].(map[string]any)["id"] == "" {
			t.Errorf("parameters = %v", parameters)
		}
	})

	t.Run("category streams", func(t *testing.T) {
		streams := []struct {
			name     string
			category string
			status   int
		}{
			{name: "admin-activity", status: 200},
			{name: "client-alert", category: "CLIENT_DEVICES", status: 200},
			{name: "update-alert", category: "UPDATES", status: 200},
			{name: "threat-alert", category: "SECURITY", status: 200},
			{name: "device-alert", status: 200},
			{name: "next-ai-alert", status: 200},
			{name: "nope", status: 404},
		}

		for _, stream := range streams {
			status, _ := harness.call(http.MethodPost, root+"/v2/api/site/default/system-log/"+stream.name, mockcontroller.DefaultAPIKey, map[string]any{"pageSize": 1000})
			if status != stream.status {
				t.Errorf("%s: status = %d, want %d", stream.name, status, stream.status)

				continue
			}

			if stream.category == "" {
				continue
			}

			entries := harness.data(http.MethodPost, root+"/v2/api/site/default/system-log/"+stream.name, map[string]any{"pageSize": 1000})
			if len(entries) < 5 || len(entries) != count(entries, "category", stream.category) {
				t.Errorf("%s: %d entries, %d of category %s", stream.name, len(entries), count(entries, "category", stream.category), stream.category)
			}
		}
	})

	t.Run("administrator activity has its own shape", func(t *testing.T) {
		stream := root + "/v2/api/site/default/system-log/admin-activity"
		entries := harness.data(http.MethodPost, stream, map[string]any{"pageSize": 1000})

		if len(entries) != 12 {
			t.Fatalf("got %d entries, want the 12 audit events", len(entries))
		}

		entry := entries[0]
		if entry["key"] != "EVT_AD_Login" || entry["message"] != "{ADMIN} signed in from 192.168.10.20." || entry["platform"] != "WEB" || entry["ip"] == "" ||
			entry["admin"].(map[string]any)["name"] != "admin" {
			t.Errorf("entry = %v", entry)
		}

		for _, absent := range []string{"category", "severity", "parameters", "message_raw"} {
			if _, present := entry[absent]; present {
				t.Errorf("entry has %q, which this stream does not carry", absent)
			}
		}

		if status, _ := harness.call(http.MethodGet, stream, mockcontroller.DefaultAPIKey, nil); status == 200 {
			t.Errorf("GET on the stream succeeded; it is POST only")
		}
	})

	t.Run("legacy lists", func(t *testing.T) {
		events := harness.data(http.MethodGet, legacy+"/stat/event", nil)
		alarms := harness.data(http.MethodGet, legacy+"/stat/alarm", nil)
		limited := harness.data(http.MethodPost, legacy+"/stat/event", map[string]any{"_limit": 5})
		recent := harness.data(http.MethodPost, legacy+"/stat/event", map[string]any{"within": 1})

		if len(events) < 60 || len(alarms) < 8 || len(alarms) >= len(events) || len(limited) != 5 || len(recent) != 8 {
			t.Errorf("events %d alarms %d limited %d recent %d", len(events), len(alarms), len(limited), len(recent))
		}

		if events[0]["key"] != "EVT_WU_Connected" || events[0]["msg"] == "" || events[0]["hostname"] != "iPad Air" || events[0]["ap_name"] != "AP Living Room" {
			t.Errorf("first legacy event = %v", events[0])
		}
	})
}

func count(items []map[string]any, field string, value any) int {
	total := 0

	for _, item := range items {
		if item[field] == value {
			total++
		}
	}

	return total
}

func first(items []map[string]any) map[string]any {
	if len(items) == 0 {
		return nil
	}

	return items[0]
}

func TestFailureAndLatencyInjection(t *testing.T) {
	t.Parallel()

	harness := newHarness(t,
		mockcontroller.WithFailure("/api/", http.StatusNotFound),
		mockcontroller.WithFailure("/v2/", http.StatusInternalServerError),
		mockcontroller.WithLatency(20*time.Millisecond),
	)

	cases := []struct {
		name string
		path string
		want int
	}{
		{name: "legacy fails as configured", path: legacy + "/stat/device", want: 404},
		{name: "v2 fails as configured", path: root + "/v2/api/site/default/trafficrules", want: 500},
		{name: "official still answers", path: root + "/integration/v1/sites", want: 200},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			started := time.Now()

			status, payload := harness.call(http.MethodGet, tc.path, mockcontroller.DefaultAPIKey, nil)
			if status != tc.want || !json.Valid(payload) {
				t.Errorf("status = %d, want %d: %s", status, tc.want, payload)
			}

			if elapsed := time.Since(started); elapsed < 20*time.Millisecond {
				t.Errorf("answered after %s, want the injected latency", elapsed)
			}
		})
	}

	t.Run("failures can be cleared and injected at run time", func(t *testing.T) {
		harness.mock.ClearFailures()

		if status, _ := harness.call(http.MethodGet, legacy+"/stat/device", mockcontroller.DefaultAPIKey, nil); status != 200 {
			t.Errorf("after clearing: status = %d", status)
		}

		harness.mock.InjectFailure("/integration/v1/sites", http.StatusServiceUnavailable)

		if status, _ := harness.call(http.MethodGet, root+"/integration/v1/sites", mockcontroller.DefaultAPIKey, nil); status != 503 {
			t.Errorf("after injecting: status = %d", status)
		}
	})
}

func TestExtraHandler(t *testing.T) {
	t.Parallel()

	cloud := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte(`{"path":"` + request.URL.Path + `"}`))
	})
	harness := newHarness(t, mockcontroller.WithExtraHandler("/cloud/", cloud))

	status, payload := harness.call(http.MethodGet, "/cloud/v1/hosts", "", nil)
	if status != 200 || string(payload) != `{"path":"/cloud/v1/hosts"}` {
		t.Errorf("extra handler: %d %s", status, payload)
	}

	if status, _ := harness.call(http.MethodGet, root+"/integration/v1/sites", mockcontroller.DefaultAPIKey, nil); status != 200 {
		t.Errorf("network application behind an extra handler: %d", status)
	}
}

func TestDeterminism(t *testing.T) {
	t.Parallel()

	clock := func() time.Time { return time.Date(2026, time.July, 1, 9, 15, 30, 0, time.UTC) }
	left := newHarness(t, mockcontroller.WithClock(clock))
	right := newHarness(t, mockcontroller.WithClock(clock))
	other := newHarness(t, mockcontroller.WithClock(clock), mockcontroller.WithSeed(7))
	siteID := left.siteID(mockcontroller.DefaultSiteName)
	lakeID := left.siteID(mockcontroller.LakeHouseSiteName)
	official := root + "/integration/v1/sites/" + siteID
	device := find(left.data(http.MethodGet, official+"/devices", nil), "name", "Core Switch")["id"].(string)

	for _, harness := range []*harness{left, right, other} {
		harness.admin(http.MethodPost, legacy+"/cmd/devmgr", map[string]any{"cmd": "restart", "mac": coreMAC})
		harness.admin(http.MethodPost, official+"/networks", map[string]any{"name": "Lab", "vlanId": 50, "management": "GATEWAY", "enabled": true})
		harness.admin(http.MethodPost, official+"/hotspot/vouchers", map[string]any{"name": "Party", "timeLimitMinutes": 120})
	}

	reads := []struct {
		method string
		path   string
		body   any
	}{
		{method: http.MethodGet, path: "/status"},
		{method: http.MethodGet, path: root + "/integration/v1/info"},
		{method: http.MethodGet, path: root + "/integration/v1/sites"},
		{method: http.MethodGet, path: official + "/devices?limit=200"},
		{method: http.MethodGet, path: official + "/devices/" + device},
		{method: http.MethodGet, path: official + "/devices/" + device + "/statistics/latest"},
		{method: http.MethodGet, path: official + "/clients?limit=200"},
		{method: http.MethodGet, path: official + "/networks"},
		{method: http.MethodGet, path: official + "/hotspot/vouchers"},
		{method: http.MethodGet, path: official + "/nope"},
		{method: http.MethodGet, path: root + "/integration/v1/sites/" + lakeID + "/devices"},
		{method: http.MethodGet, path: legacy + "/stat/device"},
		{method: http.MethodGet, path: legacy + "/stat/sta"},
		{method: http.MethodGet, path: legacy + "/stat/health"},
		{method: http.MethodGet, path: legacy + "/stat/event"},
		{method: http.MethodGet, path: legacy + "/stat/alarm"},
		{method: http.MethodGet, path: legacy + "/stat/sitedpi"},
		{method: http.MethodGet, path: legacy + "/rest/setting"},
		{method: http.MethodGet, path: legacy + "/rest/networkconf"},
		{method: http.MethodGet, path: legacy + "/rest/user"},
		{method: http.MethodGet, path: root + "/api/stat/admin"},
		{method: http.MethodGet, path: root + "/api/self"},
		{method: http.MethodGet, path: root + "/api/s/lakehouse/stat/health"},
		{method: http.MethodPost, path: legacy + "/stat/report/5minutes.site", body: map[string]any{}},
		{method: http.MethodPost, path: legacy + "/stat/report/5minutes.gw", body: map[string]any{}},
		{method: http.MethodPost, path: legacy + "/stat/report/hourly.site", body: map[string]any{}},
		{method: http.MethodGet, path: root + "/v2/api/site/default/trafficrules"},
		{method: http.MethodGet, path: root + "/v2/api/site/default/aggregated-dashboard?scale=5minutes"},
		{method: http.MethodPost, path: root + "/v2/api/site/default/system-log/all", body: map[string]any{"pageSize": 1000}},
	}

	seedDependent := 0

	for _, read := range reads {
		t.Run(read.method+" "+strings.TrimPrefix(read.path, root), func(t *testing.T) {
			leftStatus, leftBody := left.call(read.method, read.path, mockcontroller.DefaultAPIKey, read.body)
			rightStatus, rightBody := right.call(read.method, read.path, mockcontroller.DefaultAPIKey, read.body)
			_, otherBody := other.call(read.method, read.path, mockcontroller.DefaultAPIKey, read.body)

			if leftStatus != rightStatus || !bytes.Equal(leftBody, rightBody) {
				t.Errorf("responses differ:\n%s\n%s", leftBody, rightBody)
			}

			if len(leftBody) == 0 {
				t.Errorf("empty response")
			}

			if !bytes.Equal(leftBody, otherBody) {
				seedDependent++
			}
		})
	}

	if seedDependent == 0 {
		t.Errorf("a different seed changed nothing; the series ignore it")
	}

	t.Run("a different clock shifts the series", func(t *testing.T) {
		later := newHarness(t, mockcontroller.WithClock(func() time.Time { return clock().Add(3 * time.Hour) }))

		_, now := left.call(http.MethodPost, legacy+"/stat/report/5minutes.site", mockcontroller.DefaultAPIKey, map[string]any{})
		_, then := later.call(http.MethodPost, legacy+"/stat/report/5minutes.site", mockcontroller.DefaultAPIKey, map[string]any{})

		if bytes.Equal(now, then) {
			t.Errorf("reports are identical for different clocks")
		}
	})
}

func TestReports(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	now := mockcontroller.DemoTime()

	cases := []struct {
		name      string
		report    string
		body      map[string]any
		wantCount int
		wantAttrs []string
		notAttrs  []string
	}{
		{name: "24 hours of 5-minute samples", report: "5minutes.site", body: map[string]any{}, wantCount: 288, wantAttrs: []string{"time", "wan-rx_bytes", "wan-tx_bytes", "num_sta"}},
		{name: "requested attributes only", report: "5minutes.site", body: map[string]any{"attrs": []string{"num_sta", "time"}}, wantCount: 288, wantAttrs: []string{"time", "num_sta"}, notAttrs: []string{"wan-rx_bytes"}},
		{name: "explicit window", report: "5minutes.site", body: map[string]any{"start": now.Add(-time.Hour).UnixMilli(), "end": now.UnixMilli()}, wantCount: 12},
		{name: "window in the future is empty", report: "5minutes.site", body: map[string]any{"start": now.Add(time.Hour).UnixMilli(), "end": now.Add(2 * time.Hour).UnixMilli()}, wantCount: 0},
		{name: "gateway latency", report: "5minutes.gw", body: map[string]any{"attrs": []string{"latency_avg", "time"}}, wantCount: 288, wantAttrs: []string{"latency_avg"}},
		{name: "hourly", report: "hourly.site", body: map[string]any{}, wantCount: 288, wantAttrs: []string{"wan-rx_bytes"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			samples := harness.data(http.MethodPost, legacy+"/stat/report/"+tc.report, tc.body)
			if len(samples) != tc.wantCount {
				t.Fatalf("got %d samples, want %d", len(samples), tc.wantCount)
			}

			for index, sample := range samples {
				for _, attr := range tc.wantAttrs {
					if _, present := sample[attr]; !present {
						t.Fatalf("sample %d lacks %q: %v", index, attr, sample)
					}
				}

				for _, attr := range tc.notAttrs {
					if _, present := sample[attr]; present {
						t.Fatalf("sample %d has unrequested %q", index, attr)
					}
				}

				if index > 0 && sample["time"].(float64) <= samples[index-1]["time"].(float64) {
					t.Fatalf("samples are not in ascending order at %d", index)
				}
			}
		})
	}

	t.Run("traffic follows a daily curve", func(t *testing.T) {
		samples := harness.data(http.MethodPost, legacy+"/stat/report/5minutes.site", map[string]any{})

		night, evening := 0.0, 0.0

		for _, sample := range samples {
			at := time.UnixMilli(int64(sample["time"].(float64))).UTC()

			switch at.Hour() {
			case 3, 4:
				night += sample["wan-rx_bytes"].(float64)
			case 19, 20:
				evening += sample["wan-rx_bytes"].(float64)
			}
		}

		if evening < 5*night {
			t.Errorf("evening download %.0f is not well above the night's %.0f", evening, night)
		}
	})

	if status, _ := harness.call(http.MethodPost, legacy+"/stat/report/weekly.site", mockcontroller.DefaultAPIKey, map[string]any{}); status != 404 {
		t.Errorf("unknown report = %d, want 404", status)
	}
}

func TestFixture(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	official := root + "/integration/v1/sites/" + harness.siteID(mockcontroller.DefaultSiteName)
	lake := root + "/integration/v1/sites/" + harness.siteID(mockcontroller.LakeHouseSiteName)
	devices := harness.data(http.MethodGet, official+"/devices?limit=200", nil)
	clients := harness.data(http.MethodGet, official+"/clients?limit=200", nil)
	stations := harness.data(http.MethodGet, legacy+"/stat/sta", nil)

	counts := []struct {
		name string
		got  int
		want int
	}{
		{name: "devices", got: len(devices), want: 9},
		{name: "online devices", got: count(devices, "state", "ONLINE"), want: 7},
		{name: "offline devices", got: count(devices, "state", "OFFLINE"), want: 1},
		{name: "pending devices", got: count(devices, "state", "PENDING_ADOPTION"), want: 1},
		{name: "devices with an update", got: count(devices, "firmwareUpdatable", true), want: 1},
		{name: "official clients", got: len(clients), want: 47},
		{name: "wired clients", got: count(clients, "type", "WIRED"), want: 22},
		{name: "wireless clients", got: count(clients, "type", "WIRELESS"), want: 24},
		{name: "VPN clients", got: count(clients, "type", "VPN"), want: 1},
		{name: "legacy clients", got: len(stations), want: 46},
		{name: "guests", got: count(stations, "is_guest", true), want: 3},
		{name: "2.4 GHz clients", got: count(stations, "radio", "ng"), want: 15},
		{name: "6 GHz clients", got: count(stations, "radio", "6e"), want: 2},
		{name: "blocked known clients", got: count(harness.data(http.MethodGet, legacy+"/rest/user", nil), "blocked", true), want: 1},
		{name: "lake house devices", got: len(harness.data(http.MethodGet, lake+"/devices", nil)), want: 3},
		{name: "lake house clients", got: len(harness.data(http.MethodGet, lake+"/clients", nil)), want: 6},
		{name: "administrators", got: len(harness.data(http.MethodGet, root+"/api/stat/admin", nil)), want: 2},
		{name: "core switch ports", got: len(harness.legacyDevice(coreMAC)["port_table"].([]any)), want: 26},
		{name: "legacy DPI statistics are empty like on a current controller", got: len(harness.data(http.MethodGet, legacy+"/stat/sitedpi", nil)), want: 0},
	}

	for _, tc := range counts {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Errorf("got %d, want %d", tc.got, tc.want)
			}
		})
	}

	t.Run("the mesh access point has a wireless uplink", func(t *testing.T) {
		mesh := find(harness.data(http.MethodGet, legacy+"/stat/device", nil), "name", "AP Hallway Mesh")
		if uplink := mesh["uplink"].(map[string]any); uplink["type"] != "wireless" || uplink["uplink_device_name"] != "AP Living Room" {
			t.Errorf("uplink = %v", uplink)
		}
	})

	t.Run("the gateway has two internet connections", func(t *testing.T) {
		gateway := find(harness.data(http.MethodGet, legacy+"/stat/device", nil), "name", "Dream Machine Pro Max")
		if gateway["wan1"] == nil || gateway["wan2"] == nil {
			t.Fatalf("gateway = %v", gateway)
		}

		primary, backup := gateway["wan1"].(map[string]any), gateway["wan2"].(map[string]any)
		if primary["is_uplink"] != true || primary["ifname"] != "eth9" || primary["ip"] != "203.0.113.42" || backup["is_uplink"] != false {
			t.Errorf("wan1 = %v, wan2 = %v", primary, backup)
		}

		uplink := gateway["uplink"].(map[string]any)
		if uplink["name"] != "eth9" || uplink["xput_down"] != 942.6 || uplink["xput_up"] != 471.3 || uplink["latency"] != float64(4) {
			t.Errorf("uplink = %v", uplink)
		}
	})

	t.Run("the gateway's uplink is the provider's modem", func(t *testing.T) {
		gateway := find(harness.data(http.MethodGet, legacy+"/stat/device", nil), "name", "Dream Machine Pro Max")
		uplink := gateway["uplink"].(map[string]any)

		if uplink["uplink_source"] != "lldp_uplink" || find(harness.data(http.MethodGet, legacy+"/stat/device", nil), "mac", uplink["uplink_mac"]) != nil {
			t.Errorf("uplink = %v", uplink)
		}
	})

	t.Run("console users", func(t *testing.T) {
		if status, _ := harness.call(http.MethodGet, mockcontroller.UsersPath, "", nil); status != 401 {
			t.Errorf("without a key: status = %d, want 401", status)
		}

		var response struct {
			Code  int              `json:"code"`
			CodeS string           `json:"codeS"`
			Data  []map[string]any `json:"data"`
		}
		if unmarshalErr := json.Unmarshal(harness.admin(http.MethodGet, mockcontroller.UsersPath, nil), &response); unmarshalErr != nil {
			t.Fatal(unmarshalErr)
		}

		if response.Code != 1 || response.CodeS != "SUCCESS" || len(response.Data) != 2 {
			t.Fatalf("response = %+v", response)
		}

		owner, viewer := response.Data[0], response.Data[1]
		if owner["username"] != "admin" || owner["roles"].([]any)[0].(map[string]any)["system_key"] != "owner" || owner["login_time"] == nil ||
			viewer["username"] != "viewer" || len(viewer["scopes"].([]any)) != 3 {
			t.Errorf("owner = %v\nviewer = %v", owner, viewer)
		}

		harness.mock.InjectFailure(mockcontroller.UsersPath, http.StatusNotFound)
		defer harness.mock.ClearFailures()

		if status, _ := harness.call(http.MethodGet, mockcontroller.UsersPath, mockcontroller.DefaultAPIKey, nil); status != 404 {
			t.Errorf("with an injected failure: status = %d, want 404", status)
		}
	})

	t.Run("ports carry the fields of a real port table", func(t *testing.T) {
		port := portOf(t, harness.legacyDevice(coreMAC), 9)
		for _, field := range []string{"enable", "enabled", "forward", "poe_caps", "port_poe", "media", "speed_caps", "is_uplink", "satisfaction"} {
			if _, present := port[field]; !present {
				t.Errorf("port lacks %q: %v", field, port)
			}
		}
	})

	t.Run("health splits the internet connection over wan and www", func(t *testing.T) {
		health := harness.data(http.MethodGet, legacy+"/stat/health", nil)
		wan, www, vpn := find(health, "subsystem", "wan"), find(health, "subsystem", "www"), find(health, "subsystem", "vpn")
		monitors := wan["uptime_stats"].(map[string]any)["WAN2"].(map[string]any)["alerting_monitors"].([]any)

		if len(monitors) != 2 || monitors[0].(map[string]any)["availability"] != 99.41 || wan["isp_name"] != "Nordlicht Fiber" || wan["latency"] != nil {
			t.Errorf("wan = %v", wan)
		}

		if www["latency"] != float64(4) || www["xput_down"] != 942.6 || www["isp_name"] != nil || len(vpn) != 2 {
			t.Errorf("www = %v, vpn = %v", www, vpn)
		}
	})

	t.Run("aggregated dashboard", func(t *testing.T) {
		var board map[string]any
		if unmarshalErr := json.Unmarshal(harness.admin(http.MethodGet, root+"/v2/api/site/default/aggregated-dashboard?scale=5minutes", nil), &board); unmarshalErr != nil {
			t.Fatal(unmarshalErr)
		}

		activity := board["wan_activity"].(map[string]any)
		history := activity["total_activity"].(map[string]any)["history"].([]any)
		groups := activity["network_groups"].([]any)
		applications := board["traffic_identification"].(map[string]any)["usage_by_app"].([]any)
		clients := board["most_active_clients"].(map[string]any)["usage_by_client"].([]any)
		latest := board["internet"].(map[string]any)["speed_test"].(map[string]any)["latest"].(map[string]any)

		if len(history) != 288 || len(groups) != 2 || len(applications) != 10 || len(clients) != 10 || latest["wan_networkgroup"] != "WAN" {
			t.Fatalf("history %d, groups %d, applications %d, clients %d, latest %v", len(history), len(groups), len(applications), len(clients), latest)
		}

		sample := history[287].(map[string]any)
		for _, field := range []string{"timestamp", "avg_rx_rate_bps", "avg_tx_rate_bps", "max_rx_rate_bps", "avg_latency_ms", "avg_packet_loss_pct", "client_count"} {
			if _, present := sample[field]; !present {
				t.Errorf("sample lacks %q: %v", field, sample)
			}
		}

		if application := applications[0].(map[string]any); application["application"] != float64(94) || application["name"] != nil {
			t.Errorf("application = %v", application)
		}

		if clients[0].(map[string]any)["display_name"] != "NAS" || groups[1].(map[string]any)["isp_name"].([]any)[0] != "Polarnetz Mobile LTE" {
			t.Errorf("clients[0] = %v, groups[1] = %v", clients[0], groups[1])
		}

		var windowed map[string]any

		query := fmt.Sprintf("?scale=5minutes&start=%d&end=%d", mockcontroller.DemoTime().Add(-time.Hour).UnixMilli(), mockcontroller.DemoTime().UnixMilli())
		if unmarshalErr := json.Unmarshal(harness.admin(http.MethodGet, root+"/v2/api/site/default/aggregated-dashboard"+query, nil), &windowed); unmarshalErr != nil {
			t.Fatal(unmarshalErr)
		}

		if got := len(windowed["wan_activity"].(map[string]any)["total_activity"].(map[string]any)["history"].([]any)); got != 12 {
			t.Errorf("windowed history has %d samples, want 12", got)
		}
	})

	t.Run("device details", func(t *testing.T) {
		living := find(devices, "name", "AP Living Room")["id"].(string)

		var details map[string]any
		if unmarshalErr := json.Unmarshal(harness.admin(http.MethodGet, official+"/devices/"+living, nil), &details); unmarshalErr != nil {
			t.Fatal(unmarshalErr)
		}

		radios := details["interfaces"].(map[string]any)["radios"].([]any)
		if len(radios) != 3 || details["uplink"].(map[string]any)["deviceId"] != find(devices, "name", "Core Switch")["id"] {
			t.Errorf("details = %v", details)
		}
	})
}

func TestRestartedDeviceReportsOneUptimeEverywhere(t *testing.T) {
	t.Parallel()

	var elapsed atomic.Int64

	clock := func() time.Time { return mockcontroller.DemoTime().Add(time.Duration(elapsed.Load())) }
	harness := newHarness(t, mockcontroller.WithClock(clock))
	official := root + "/integration/v1/sites/" + harness.siteID(mockcontroller.DefaultSiteName)
	office := find(harness.data(http.MethodGet, official+"/devices", nil), "name", "Office Switch")["id"].(string)

	harness.admin(http.MethodPost, legacy+"/cmd/devmgr", map[string]any{"cmd": "restart", "mac": officeMAC})

	steps := []struct {
		name    string
		advance time.Duration
		want    float64
	}{
		{name: "right after the restart", want: 5},
		{name: "a minute later", advance: time.Minute, want: 65},
	}

	for _, step := range steps {
		elapsed.Store(int64(step.advance))

		device := harness.legacyDevice(officeMAC)

		var statistics map[string]any
		if unmarshalErr := json.Unmarshal(harness.admin(http.MethodGet, official+"/devices/"+office+"/statistics/latest", nil), &statistics); unmarshalErr != nil {
			t.Fatal(unmarshalErr)
		}

		if device["uptime"] != step.want || statistics["uptimeSec"] != step.want || device["state"] != float64(1) ||
			device["system-stats"].(map[string]any)["uptime"] != fmt.Sprint(int(step.want)) {
			t.Errorf("%s: legacy %v, statistics %v, system-stats %v, state %v; want %v everywhere and online",
				step.name, device["uptime"], statistics["uptimeSec"], device["system-stats"], device["state"], step.want)
		}
	}
}

func TestBuiltInObjectsCannotBeDeleted(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	official := root + "/integration/v1/sites/" + harness.siteID(mockcontroller.DefaultSiteName)
	networks := harness.data(http.MethodGet, official+"/networks", nil)
	profiles := harness.data(http.MethodGet, legacy+"/rest/portconf", nil)
	internal := harness.data(http.MethodGet, legacy+"/rest/networkconf", nil)

	cases := []struct {
		name string
		path string
		want int
	}{
		{name: "default network", path: official + "/networks/" + find(networks, "name", "Default")["id"].(string), want: 400},
		{name: "other network", path: official + "/networks/" + find(networks, "name", "Servers")["id"].(string), want: 200},
		{name: "built-in port profile", path: legacy + "/rest/portconf/" + find(profiles, "name", "All")["_id"].(string), want: 400},
		{name: "own port profile", path: legacy + "/rest/portconf/" + find(profiles, "name", "IoT")["_id"].(string), want: 200},
		{name: "default LAN of the internal API", path: legacy + "/rest/networkconf/" + find(internal, "name", "Default")["_id"].(string), want: 400},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, payload := harness.call(http.MethodDelete, tc.path, mockcontroller.DefaultAPIKey, nil)
			if status != tc.want {
				t.Errorf("status = %d, want %d: %s", status, tc.want, payload)
			}
		})
	}

	if len(harness.data(http.MethodGet, official+"/networks", nil)) != len(networks)-1 {
		t.Errorf("the default network is gone, or the other one is not")
	}
}

func TestOfficialWritesNeedTheRequiredFields(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	official := root + "/integration/v1/sites/" + harness.siteID(mockcontroller.DefaultSiteName)

	for _, descriptor := range resource.Builtin().All() {
		if descriptor.Family != resource.FamilyIntegration {
			continue
		}

		t.Run(string(descriptor.Kind), func(t *testing.T) {
			collection := official + "/" + descriptor.Path
			sample := mockcontroller.SampleSpec(descriptor.Path)
			sample[descriptor.NameField] = "required-" + string(descriptor.Kind)

			if len(sample) < 2 {
				t.Fatalf("no sample for %s", descriptor.Path)
			}

			existing := harness.data(http.MethodGet, collection, nil)[0]
			summaryOnly := map[string]any{descriptor.NameField: existing[descriptor.NameField]}

			// A body that is only a name, as a client would send that took a
			// trimmed object for the whole one.
			if status, _ := harness.call(http.MethodPost, collection, mockcontroller.DefaultAPIKey, map[string]any{descriptor.NameField: "bare"}); status != 400 {
				t.Errorf("create without the required fields = %d, want 400", status)
			}

			if status, _ := harness.call(http.MethodPut, collection+"/"+existing["id"].(string), mockcontroller.DefaultAPIKey, summaryOnly); status != 400 {
				t.Errorf("update without the required fields = %d, want 400", status)
			}

			for field := range sample {
				if field == descriptor.NameField {
					continue
				}

				incomplete := maps.Clone(sample)
				delete(incomplete, field)

				if field == "ipv4Address" {
					continue
				}

				status, payload := harness.call(http.MethodPost, collection, mockcontroller.DefaultAPIKey, incomplete)
				if status != 400 || !strings.Contains(string(payload), field) {
					t.Errorf("create without %q = %d, want 400 naming the field: %s", field, status, payload)
				}
			}

			if status, payload := harness.call(http.MethodPost, collection, mockcontroller.DefaultAPIKey, sample); status != 201 {
				t.Errorf("create with the sample = %d: %s", status, payload)
			}
		})
	}
}

func TestListFilter(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	official := root + "/integration/v1/sites/" + harness.siteID(mockcontroller.DefaultSiteName)

	cases := []struct {
		name   string
		path   string
		filter string
		status int
		want   int
	}{
		{name: "string", path: "/networks", filter: "name.eq('Trusted')", status: 200, want: 1},
		{name: "number", path: "/networks", filter: "vlanId.eq(20)", status: 200, want: 1},
		{name: "boolean", path: "/networks", filter: "default.eq(true)", status: 200, want: 1},
		{name: "nested field that the summary trims", path: "/firewall/policies", filter: "action.type.eq('BLOCK')", status: 200, want: 5},
		{name: "shared name", path: "/firewall/policies", filter: "name.eq('Allow All Traffic')", status: 200, want: 3},
		{name: "no match", path: "/networks", filter: "name.eq('Nope')", status: 200, want: 0},
		{name: "unknown field", path: "/networks", filter: "nope.eq('x')", status: 200, want: 0},
		{name: "devices are not filtered silently", path: "/networks", filter: "name.like('T*')", status: 400},
		{name: "combined expressions", path: "/networks", filter: "and(name.eq('a'),vlanId.eq(1))", status: 400},
		{name: "garbage", path: "/networks", filter: "name", status: 400},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			target := official + tc.path + "?limit=200&filter=" + url.QueryEscape(tc.filter)

			status, payload := harness.call(http.MethodGet, target, mockcontroller.DefaultAPIKey, nil)
			if status != tc.status {
				t.Fatalf("status = %d, want %d: %s", status, tc.status, payload)
			}

			if tc.status != 200 {
				return
			}

			var page struct {
				TotalCount int              `json:"totalCount"`
				Data       []map[string]any `json:"data"`
			}
			if unmarshalErr := json.Unmarshal(payload, &page); unmarshalErr != nil {
				t.Fatal(unmarshalErr)
			}

			if len(page.Data) != tc.want || page.TotalCount != tc.want {
				t.Errorf("got %d items (total %d), want %d", len(page.Data), page.TotalCount, tc.want)
			}
		})
	}

	if status, _ := harness.call(http.MethodGet, legacy+"/rest/portconf?filter=name.eq('All')", mockcontroller.DefaultAPIKey, nil); status != 400 {
		t.Errorf("a filter on the internal API = %d, want 400 instead of an unfiltered list", status)
	}
}

func TestMemoryIsBounded(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)

	for index := range 1100 {
		harness.admin(http.MethodPost, legacy+"/cmd/devmgr", map[string]any{"cmd": "set-locate", "mac": coreMAC})

		// Restarts log two events each; distinct query strings make
		// distinct request keys.
		harness.admin(http.MethodPost, legacy+"/cmd/devmgr?n="+fmt.Sprint(index), map[string]any{"cmd": "restart", "mac": officeMAC})
	}

	for index := range 3200 {
		harness.call(http.MethodGet, fmt.Sprintf("/status?n=%d", index), "", nil)
	}

	events := harness.data(http.MethodPost, root+"/v2/api/site/default/system-log/all", map[string]any{"pageSize": 1000, "pageNumber": 1})
	requests := harness.mock.Requests()

	checks := []struct {
		name string
		got  int
		max  int
	}{
		{name: "recorded actions", got: len(harness.mock.Actions()), max: 1000},
		{name: "events on the second page of a thousand", got: len(events), max: 1000},
		{name: "distinct request keys", got: len(requests), max: 4097},
	}

	for _, check := range checks {
		if check.got > check.max || check.got == 0 {
			t.Errorf("%s: %d, want between 1 and %d", check.name, check.got, check.max)
		}
	}

	if requests[mockcontroller.OtherRequests] == 0 || harness.mock.RequestCount() < 5400 {
		t.Errorf("requests beyond the bound are not counted: other = %d, total = %d", requests[mockcontroller.OtherRequests], harness.mock.RequestCount())
	}

	if last := harness.mock.Actions(); last[len(last)-1].Command != "restart" {
		t.Errorf("the newest action was dropped instead of the oldest")
	}
}

func TestReadOnlyKeyNeedsAnExplicitChoice(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		options []mockcontroller.Option
		key     string
		want    int
	}{
		{name: "defaults accept the default read-only key", key: mockcontroller.DefaultReadOnlyAPIKey, want: 200},
		{name: "a custom key retires the default read-only key", options: []mockcontroller.Option{mockcontroller.WithAPIKey("own")}, key: mockcontroller.DefaultReadOnlyAPIKey, want: 401},
		{name: "a custom key works", options: []mockcontroller.Option{mockcontroller.WithAPIKey("own")}, key: "own", want: 200},
		{name: "an explicit read-only key works", options: []mockcontroller.Option{mockcontroller.WithAPIKey("own"), mockcontroller.WithReadOnlyAPIKey("look")}, key: "look", want: 200},
		{name: "no key is never the read-only key", options: []mockcontroller.Option{mockcontroller.WithAPIKey("own")}, key: "", want: 401},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			harness := newHarness(t, tc.options...)

			if status, _ := harness.call(http.MethodGet, root+"/integration/v1/sites", tc.key, nil); status != tc.want {
				t.Errorf("status = %d, want %d", status, tc.want)
			}
		})
	}
}

func TestPersonalWifiNeedsAPassphrase(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	official := root + "/integration/v1/sites/" + harness.siteID(mockcontroller.DefaultSiteName) + "/wifi/broadcasts"
	lake := root + "/integration/v1/sites/" + harness.siteID(mockcontroller.LakeHouseSiteName) + "/wifi/broadcasts"

	t.Run("every personal SSID of the fixture has a fake passphrase", func(t *testing.T) {
		personal := 0

		for _, collection := range []string{official, lake} {
			for _, summary := range harness.data(http.MethodGet, collection, nil) {
				var detail map[string]any
				if unmarshalErr := json.Unmarshal(harness.admin(http.MethodGet, collection+"/"+summary["id"].(string), nil), &detail); unmarshalErr != nil {
					t.Fatal(unmarshalErr)
				}

				security := detail["securityConfiguration"].(map[string]any)
				if !strings.Contains(security["type"].(string), "PERSONAL") {
					continue
				}

				personal++

				passphrase, _ := security["passphrase"].(string)
				if !strings.HasPrefix(passphrase, "demo-") || len(passphrase) < 8 || len(passphrase) > 63 {
					t.Errorf("%s: passphrase %q is not an obviously fake one of 8 to 63 characters", detail["name"], passphrase)
				}

				if listed := summary["securityConfiguration"].(map[string]any); listed["passphrase"] != nil {
					t.Errorf("%s: the list shows the passphrase", detail["name"])
				}
			}
		}

		if personal != 4 {
			t.Errorf("found %d personal SSIDs, want 4", personal)
		}
	})

	body := func(name, mode string, passphrase any) map[string]any {
		security := map[string]any{"type": mode}
		if passphrase != nil {
			security["passphrase"] = passphrase
		}

		created := mockcontroller.SampleSpec("wifi/broadcasts")
		created["name"], created["securityConfiguration"] = name, security

		return created
	}

	cases := []struct {
		name       string
		mode       string
		passphrase any
		want       int
	}{
		{name: "open needs none", mode: "OPEN", want: 201},
		{name: "enterprise needs none", mode: "WPA2_ENTERPRISE", want: 201},
		{name: "WPA2 without", mode: "WPA2_PERSONAL", want: 400},
		{name: "WPA3 without", mode: "WPA3_PERSONAL", want: 400},
		{name: "mixed without", mode: "WPA2_WPA3_PERSONAL", want: 400},
		{name: "empty", mode: "WPA2_PERSONAL", passphrase: "", want: 400},
		{name: "too short", mode: "WPA2_PERSONAL", passphrase: "demo-12", want: 400},
		{name: "too long", mode: "WPA2_PERSONAL", passphrase: strings.Repeat("d", 64), want: 400},
		{name: "not a string", mode: "WPA2_PERSONAL", passphrase: 12345678, want: 400},
		{name: "shortest", mode: "WPA2_PERSONAL", passphrase: "demo-123", want: 201},
		{name: "longest", mode: "WPA3_PERSONAL", passphrase: strings.Repeat("d", 63), want: 201},
	}

	for index, tc := range cases {
		t.Run("create: "+tc.name, func(t *testing.T) {
			status, payload := harness.call(http.MethodPost, official, mockcontroller.DefaultAPIKey, body(fmt.Sprintf("ssid-%d", index), tc.mode, tc.passphrase))
			if status != tc.want {
				t.Errorf("status = %d, want %d: %s", status, tc.want, payload)
			}
		})
	}

	t.Run("switching an open SSID to a personal mode", func(t *testing.T) {
		guest := find(harness.data(http.MethodGet, official, nil), "name", "Nordlicht Guest")["id"].(string)

		if status, _ := harness.call(http.MethodPut, official+"/"+guest, mockcontroller.DefaultAPIKey, body("Nordlicht Guest", "WPA2_PERSONAL", nil)); status != 400 {
			t.Errorf("without a passphrase = %d, want 400", status)
		}

		if status, payload := harness.call(http.MethodPut, official+"/"+guest, mockcontroller.DefaultAPIKey, body("Nordlicht Guest", "WPA2_PERSONAL", "demo-guest-passphrase")); status != 200 {
			t.Errorf("with a passphrase = %d: %s", status, payload)
		}
	})
}
