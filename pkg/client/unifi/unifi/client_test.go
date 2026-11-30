package unifi_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// fixture is a client wired to a mock controller.
type fixture struct {
	t      *testing.T
	mock   *mockcontroller.Server
	client *unifi.Client
	url    string
	site   api.Site
}

func newFixture(t *testing.T, setters ...mockcontroller.Option) *fixture {
	t.Helper()

	mock := mockcontroller.New(append([]mockcontroller.Option{mockcontroller.WithDeterministic()}, setters...)...)
	server := httptest.NewServer(mock)
	t.Cleanup(server.Close)

	created := &fixture{t: t, mock: mock, url: server.URL + mockcontroller.PathPrefix}
	created.client = created.newClient(mockcontroller.DefaultAPIKey)

	sites, err := created.client.Sites(t.Context())
	if err != nil {
		t.Fatalf("Sites() error = %v", err)
	}

	created.site = sites[0]

	return created
}

func (fixture *fixture) newClient(apiKey string, extra ...unifi.Option) *unifi.Client {
	setters := append([]unifi.Option{
		unifi.WithAPIKey(apiKey),
		unifi.WithClock(mockcontroller.DemoTime),
		unifi.WithRetryBackoff(time.Millisecond),
		unifi.WithUserAgent("unifi-cli/test"),
	}, extra...)

	return unifi.New(fixture.url, setters...)
}

func (fixture *fixture) devices() []api.Device {
	fixture.t.Helper()

	devices, err := fixture.client.Devices(fixture.t.Context(), fixture.site)
	if err != nil {
		fixture.t.Fatalf("Devices() error = %v", err)
	}

	return devices
}

func (fixture *fixture) device(name string) api.Device {
	fixture.t.Helper()

	for _, device := range fixture.devices() {
		if device.Name == name {
			return device
		}
	}

	fixture.t.Fatalf("device %q not found", name)

	return api.Device{}
}

func (fixture *fixture) clients() []api.Client {
	fixture.t.Helper()

	clients, err := fixture.client.Clients(fixture.t.Context(), fixture.site)
	if err != nil {
		fixture.t.Fatalf("Clients() error = %v", err)
	}

	return clients
}

func (fixture *fixture) clientNamed(name string) api.Client {
	fixture.t.Helper()

	for _, client := range fixture.clients() {
		if client.Name == name {
			return client
		}
	}

	fixture.t.Fatalf("client %q not found", name)

	return api.Client{}
}

func port(t *testing.T, device api.Device, idx int) api.Port {
	t.Helper()

	for _, candidate := range device.Ports {
		if candidate.Idx == idx {
			return candidate
		}
	}

	t.Fatalf("device %q has no port %d", device.Name, idx)

	return api.Port{}
}

// rawOverrides reads a device's port overrides exactly as the controller
// stores them.
func rawOverrides(t *testing.T, fixture *fixture, mac string) []map[string]any {
	t.Helper()

	var response struct {
		Data []struct {
			MAC           string           `json:"mac"`
			PortOverrides []map[string]any `json:"port_overrides"`
		} `json:"data"`
	}

	raw := transport.New(fixture.url, transport.WithAPIKey(mockcontroller.DefaultAPIKey))
	if err := raw.Do(t.Context(), http.MethodGet, "/api/s/default/stat/device", nil, nil, &response); err != nil {
		t.Fatal(err)
	}

	for _, device := range response.Data {
		if device.MAC == mac {
			return device.PortOverrides
		}
	}

	t.Fatalf("device %q not found", mac)

	return nil
}

func putOverrides(t *testing.T, fixture *fixture, legacyID string, overrides []map[string]any) {
	t.Helper()

	raw := transport.New(fixture.url, transport.WithAPIKey(mockcontroller.DefaultAPIKey))
	if err := raw.Do(t.Context(), http.MethodPut, "/api/s/default/rest/device/"+legacyID, nil, map[string]any{"port_overrides": overrides}, nil); err != nil {
		t.Fatal(err)
	}
}

func lastCommand(t *testing.T, mock *mockcontroller.Server) mockcontroller.Action {
	t.Helper()

	actions := mock.Actions()
	if len(actions) == 0 {
		t.Fatal("the controller recorded no action")
	}

	return actions[len(actions)-1]
}

func requireAdvice(t *testing.T, err humane.Error, problem, advice string) {
	t.Helper()

	if err == nil {
		t.Fatalf("error = nil, want one containing %q", problem)
	}

	if display := err.Display(); !strings.Contains(display, problem) || !strings.Contains(display, advice) {
		t.Errorf("error display misses %q or %q:\n%s", problem, advice, display)
	}

	if len(err.Advice()) == 0 {
		t.Errorf("error has no advice: %v", err)
	}
}

func TestInfoAndSites(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)

	info, err := fixture.client.Info(t.Context())
	if err != nil || info.ApplicationVersion != mockcontroller.ApplicationVersion {
		t.Errorf("Info() = %+v, %v", info, err)
	}

	sites, err := fixture.client.Sites(t.Context())
	if err != nil {
		t.Fatalf("Sites() error = %v", err)
	}

	want := []api.Site{
		{ID: sites[0].ID, Name: mockcontroller.DefaultSiteName, InternalReference: mockcontroller.DefaultSiteRef},
		{ID: sites[1].ID, Name: mockcontroller.LakeHouseSiteName, InternalReference: mockcontroller.LakeHouseSiteRef},
	}
	if !slices.Equal(sites, want) || sites[0].ID == "" || sites[0].ID == sites[1].ID {
		t.Errorf("Sites() = %+v", sites)
	}
}

func TestDevicesEnriched(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)
	devices := fixture.devices()

	if len(devices) != 9 {
		t.Fatalf("got %d devices, want 9", len(devices))
	}

	byName := map[string]api.Device{}
	for _, device := range devices {
		byName[device.Name] = device
	}

	core, office, mesh, garden := byName["Core Switch"], byName["Office Switch"], byName["AP Hallway Mesh"], byName["AP Garden"]
	gateway, living := byName["Dream Machine Pro Max"], byName["AP Living Room"]

	cases := []struct {
		name string
		ok   bool
	}{
		{name: "official identity", ok: core.ID != "" && core.Model == "USW Pro Max 24 PoE" && core.IP == "192.168.99.2" && core.Version == "7.2.123"},
		{name: "MAC is lowercase colon notation", ok: core.MAC == "02:15:6d:00:01:02"},
		{name: "legacy identifier", ok: len(core.LegacyID) == 24},
		{name: "types", ok: gateway.Type == api.DeviceGateway && core.Type == api.DeviceSwitch && living.Type == api.DeviceAccessPoint},
		{name: "states", ok: core.State == api.DeviceOnline && garden.State == api.DeviceOffline && byName["USW Flex Mini"].State == api.DevicePendingAdoption},
		{name: "uptime and load", ok: core.Uptime == 988*time.Hour && core.CPUPercent == 9.6 && core.MemoryPercent == 38.4},
		{name: "traffic", ok: core.TxBytes > 4e12 && core.RxBytes > 1e12 && core.TxRateBps == 21226000*8 && core.RxRateBps > 0},
		{name: "client count", ok: core.Clients == 14 && living.Clients == 11 && garden.Clients == 0},
		{name: "wired uplink", ok: core.Uplink != nil && *core.Uplink == api.Uplink{DeviceMAC: gateway.MAC, DeviceName: gateway.Name, PortIdx: 11, SpeedMbps: 10000}},
		{name: "wireless uplink", ok: mesh.Uplink != nil && mesh.Uplink.Wireless && mesh.Uplink.DeviceName == "AP Living Room" && mesh.Uplink.SpeedMbps == 866},
		{name: "gateway has no uplink", ok: gateway.Uplink == nil},
		{name: "firmware update", ok: office.Upgradable && office.UpgradeVersion == "2.1.8" && !core.Upgradable && core.UpgradeVersion == ""},
		{name: "all ports", ok: len(core.Ports) == 26 && len(office.Ports) == 10 && len(gateway.Ports) == 11 && len(living.Ports) == 0},
		{name: "radios", ok: len(living.Radios) == 3 && len(core.Radios) == 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.ok {
				t.Errorf("check failed")
			}
		})
	}

	t.Run("ports", func(t *testing.T) {
		camera := port(t, core, 9)
		want := api.Port{
			Idx: 9, Name: "Camera Front Door", Up: true, Enabled: true, Connector: "RJ45", SpeedMbps: 100, MaxSpeedMbps: 1000,
			FullDuplex: true, PoECapable: true, PoEMode: api.PoEAuto, PoEActive: true, PoEWatts: 4.12,
			Profile: "IoT", NativeNetwork: "IoT", TxBytes: 2_100_000_000, RxBytes: 148_000_000_000,
			TxRateBps: 38_000, RxRateBps: 2_800_000, ConnectedTo: "Camera Front Door",
		}
		if camera != want {
			t.Errorf("port 9 =\n%+v, want\n%+v", camera, want)
		}

		portCases := []struct {
			name string
			port api.Port
			ok   func(port api.Port) bool
		}{
			{name: "uplink", port: port(t, core, 25), ok: func(port api.Port) bool {
				return port.Uplink && port.Connector == "SFP+" && port.MaxSpeedMbps == 10000 && port.Profile == "Trunk" && !port.PoECapable && port.PoEMode == ""
			}},
			{name: "downstream device", port: port(t, core, 18), ok: func(port api.Port) bool { return port.ConnectedTo == "Office Switch" && port.PoEWatts == 38.5 }},
			{name: "downstream access point", port: port(t, core, 17), ok: func(port api.Port) bool { return port.ConnectedTo == "AP Living Room" && port.MaxSpeedMbps == 2500 }},
			{name: "unnamed port", port: port(t, core, 14), ok: func(port api.Port) bool {
				return port.Name == "Port 14" && !port.Up && port.Enabled && port.Profile == "All" && port.NativeNetwork == "Default" && port.ConnectedTo == ""
			}},
			{name: "disabled by profile", port: port(t, core, 23), ok: func(port api.Port) bool { return !port.Enabled && port.Profile == "Disabled" && port.Name == "Spare" }},
			{name: "disabled by forwarding", port: port(t, byName["Garage Switch"], 7), ok: func(port api.Port) bool { return !port.Enabled && !port.Up }},
			{name: "port of an offline device", port: port(t, byName["Garage Switch"], 1), ok: func(port api.Port) bool { return !port.Up && !port.PoEActive && port.ConnectedTo == "" }},
		}

		for _, tc := range portCases {
			t.Run(tc.name, func(t *testing.T) {
				if !tc.ok(tc.port) {
					t.Errorf("port = %+v", tc.port)
				}
			})
		}
	})

	t.Run("radios", func(t *testing.T) {
		want := []api.Radio{
			{Band: "2.4GHz", Channel: 6, ChannelWidthMHz: 20, TxPowerDBm: 17, Clients: 7, UtilizationPercent: 34, InterferencePercent: 21, Satisfaction: 93},
			{Band: "5GHz", Channel: 44, ChannelWidthMHz: 80, TxPowerDBm: 23, Clients: 3, UtilizationPercent: 18, InterferencePercent: 6, Satisfaction: 97},
			{Band: "6GHz", Channel: 37, ChannelWidthMHz: 160, TxPowerDBm: 24, Clients: 1, UtilizationPercent: 4, InterferencePercent: 1, Satisfaction: 99},
		}
		if !slices.Equal(living.Radios, want) {
			t.Errorf("radios =\n%+v, want\n%+v", living.Radios, want)
		}
	})
}

func TestDevicesFallback(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		prefix     string
		status     int
		wantLegacy bool
		wantNames  bool
	}{
		{name: "internal API missing", prefix: "/api/", status: http.StatusNotFound},
		{name: "internal API failing", prefix: "/api/", status: http.StatusInternalServerError},
		{name: "internal API forbidden", prefix: "/api/s/default/stat/device", status: http.StatusForbidden},
		{name: "only port profiles failing", prefix: "/api/s/default/rest/portconf", status: http.StatusInternalServerError, wantLegacy: true},
		{name: "only clients failing", prefix: "/api/s/default/stat/sta", status: http.StatusNotFound, wantLegacy: true, wantNames: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fixture := newFixture(t, mockcontroller.WithFailure(tc.prefix, tc.status))
			devices := fixture.devices()

			if len(devices) != 9 {
				t.Fatalf("got %d devices, want 9", len(devices))
			}

			core := fixture.device("Core Switch")
			camera := port(t, core, 9)

			if tc.wantLegacy {
				if core.LegacyID == "" || camera.Name != "Camera Front Door" || (camera.Profile != "") != tc.wantNames {
					t.Errorf("partial failure lost too much: legacy id %q, port %+v", core.LegacyID, camera)
				}

				if tc.wantNames && camera.ConnectedTo != "" {
					t.Errorf("ConnectedTo = %q without the client list", camera.ConnectedTo)
				}

				return
			}

			want := api.Port{Idx: 9, Name: "Port 9", Up: true, Enabled: true, Connector: "RJ45", SpeedMbps: 100, MaxSpeedMbps: 1000, FullDuplex: true, PoECapable: true, PoEMode: api.PoEAuto, PoEActive: true}
			if camera != want {
				t.Errorf("port 9 =\n%+v, want\n%+v", camera, want)
			}

			checks := []struct {
				name string
				ok   bool
			}{
				{name: "no legacy id", ok: core.LegacyID == ""},
				{name: "type from features and model", ok: core.Type == api.DeviceSwitch && fixture.device("Dream Machine Pro Max").Type == api.DeviceGateway && fixture.device("AP Office").Type == api.DeviceAccessPoint},
				{name: "statistics", ok: core.Uptime == 988*time.Hour && core.CPUPercent == 9.6 && core.MemoryPercent == 38.4 && core.TxRateBps == 21226000*8},
				{name: "uplink by device id", ok: core.Uplink != nil && core.Uplink.DeviceName == "Dream Machine Pro Max" && core.Uplink.DeviceMAC == "02:15:6d:00:01:01"},
				{name: "all ports", ok: len(core.Ports) == 26 && port(t, core, 25).Connector == "SFP+" && port(t, core, 26).PoECapable == false},
				{name: "radios from frequencies", ok: slices.Equal(fixture.device("AP Living Room").Radios, []api.Radio{
					{Band: "2.4GHz", Channel: 6, ChannelWidthMHz: 20}, {Band: "5GHz", Channel: 44, ChannelWidthMHz: 80}, {Band: "6GHz", Channel: 37, ChannelWidthMHz: 160},
				})},
				{name: "offline device has no statistics", ok: fixture.device("AP Garden").Uptime == 0 && len(fixture.device("AP Garden").Radios) == 2},
			}

			for _, check := range checks {
				if !check.ok {
					t.Errorf("%s: check failed", check.name)
				}
			}
		})
	}

	t.Run("official API failing is an error", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)
		fixture.mock.InjectFailure("/integration/v1/sites/"+fixture.site.ID+"/devices", http.StatusInternalServerError)

		_, err := fixture.client.Devices(t.Context(), fixture.site)
		requireAdvice(t, err, `The devices of site "Default" cannot be listed.`, "unifi sites get")

		var statusError *transport.StatusError
		if !errors.As(err, &statusError) || statusError.StatusCode != http.StatusInternalServerError {
			t.Errorf("errors.As(StatusError) failed for %v", err)
		}
	})
}

func TestPagination(t *testing.T) {
	t.Parallel()

	for _, pageSize := range []int{1, 2, 7, 200, 100000} {
		fixture := newFixture(t)
		paged := fixture.newClient(mockcontroller.DefaultAPIKey, unifi.WithPageSize(pageSize))

		devices, err := paged.Devices(t.Context(), fixture.site)
		if err != nil || len(devices) != 9 {
			t.Errorf("page size %d: %d devices, %v", pageSize, len(devices), err)
		}

		clients, err := paged.Clients(t.Context(), fixture.site)
		if err != nil || len(clients) != 48 {
			t.Errorf("page size %d: %d clients, %v", pageSize, len(clients), err)
		}

		networks, err := paged.ListResources(t.Context(), fixture.site, descriptor(t, resource.KindNetwork))
		if err != nil || len(networks) != 6 {
			t.Errorf("page size %d: %d networks, %v", pageSize, len(networks), err)
		}
	}
}

func descriptor(t *testing.T, kind api.Kind) resource.Descriptor {
	t.Helper()

	found, known := resource.Builtin().Lookup(string(kind))
	if !known {
		t.Fatalf("kind %q is not registered", kind)
	}

	return found
}

func TestClientsEnriched(t *testing.T) {
	t.Parallel()

	fixture := newFixture(t)
	clients := fixture.clients()

	if len(clients) != 48 {
		t.Fatalf("got %d clients, want 47 connected and 1 blocked", len(clients))
	}

	connected := mockcontroller.DemoTime()

	cases := []struct {
		name  string
		check func(client api.Client) bool
	}{
		{name: "Pixel 9 Pro", check: func(client api.Client) bool {
			client.ID, client.MAC = "", ""

			return client == api.Client{
				Name: "Pixel 9 Pro", Hostname: "Pixel-9-Pro", IP: "192.168.10.101", Type: api.ClientWireless, Vendor: "Google",
				Network: "Trusted", VLAN: 10, ConnectedAt: connected.Add(-378 * time.Minute),
				UplinkDeviceMAC: "02:15:6d:00:01:11", UplinkDeviceName: "AP Living Room",
				SSID: "Nordlicht", Band: "6GHz", Channel: 37, SignalDBm: -52, Experience: 98,
				TxBytes: 38_400_000_000, RxBytes: 6_200_000_000, TxRateBps: 4_800_000, RxRateBps: 620_000, Online: true,
			}
		}},
		{name: "NAS", check: func(client api.Client) bool {
			return client.Type == api.ClientWired && client.UplinkDeviceName == "Core Switch" && client.UplinkPortIdx == 26 &&
				client.Network == "Servers" && client.VLAN == 40 && client.Vendor == "Synology" && client.Hostname == "nas" &&
				client.SSID == "" && client.Band == "" && client.Experience == 100 && len(client.MAC) == 17 && client.MAC == strings.ToLower(client.MAC)
		}},
		{name: "Kindle", check: func(client api.Client) bool {
			return client.Band == "2.4GHz" && client.Channel == 11 && client.SignalDBm == -67
		}},
		{name: "iPhone 16", check: func(client api.Client) bool { return client.Band == "5GHz" && client.Channel == 44 }},
		{name: "Guest-iPhone", check: func(client api.Client) bool {
			return client.Guest && client.SSID == "Nordlicht Guest" && client.Network == "Guest" && client.VLAN == 30
		}},
		{name: "Pixel 9 Pro (WireGuard)", check: func(client api.Client) bool {
			return client.Type == api.ClientVPN && client.MAC == "" && client.IP == "192.168.60.2" && client.Online
		}},
		{name: "Unknown ESP Device", check: func(client api.Client) bool {
			return client.Blocked && !client.Online && client.Vendor == "Espressif" && client.Type == api.ClientWireless && client.Hostname == "ESP-4F21C0"
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			index := slices.IndexFunc(clients, func(client api.Client) bool { return client.Name == tc.name })
			if index < 0 {
				t.Fatalf("client %q not found", tc.name)
			}

			if !tc.check(clients[index]) {
				t.Errorf("client = %+v", clients[index])
			}
		})
	}
}

func TestClientsFallback(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		prefix string
		status int
	}{
		{name: "internal API missing", prefix: "/api/", status: http.StatusNotFound},
		{name: "internal API failing", prefix: "/api/", status: http.StatusInternalServerError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fixture := newFixture(t, mockcontroller.WithFailure(tc.prefix, tc.status))
			clients := fixture.clients()

			if len(clients) != 47 {
				t.Fatalf("got %d clients, want the 47 connected ones", len(clients))
			}

			pixel := fixture.clientNamed("Pixel 9 Pro")
			pixel.ID, pixel.MAC = "", ""

			want := api.Client{
				Name: "Pixel 9 Pro", IP: "192.168.10.101", Type: api.ClientWireless,
				ConnectedAt:     mockcontroller.DemoTime().Add(-378 * time.Minute),
				UplinkDeviceMAC: "02:15:6d:00:01:11", UplinkDeviceName: "AP Living Room", Online: true,
			}
			if pixel != want {
				t.Errorf("client =\n%+v, want\n%+v", pixel, want)
			}

			if guest := fixture.clientNamed("Guest-iPhone"); !guest.Guest {
				t.Errorf("guest flag lost without the internal API: %+v", guest)
			}
		})
	}

	t.Run("official API failing is an error", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)
		fixture.mock.InjectFailure("/integration/v1/sites/"+fixture.site.ID+"/clients", http.StatusBadGateway)

		_, err := fixture.client.Clients(t.Context(), fixture.site)
		requireAdvice(t, err, `The clients of site "Default" cannot be listed.`, "Try again in a moment")
	})
}

func TestSetPort(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		device  string
		idx     int
		patch   api.PortPatch
		check   func(port api.Port) bool
		problem string
		advice  string
	}{
		{name: "rename", device: "Core Switch", idx: 9, patch: api.PortPatch{Name: new("Camera Porch")}, check: func(port api.Port) bool {
			return port.Name == "Camera Porch" && port.Profile == "IoT" && port.NativeNetwork == "IoT" && port.PoEWatts == 4.12
		}},
		{name: "rename a port without override", device: "Core Switch", idx: 14, patch: api.PortPatch{Name: new("Guest Room")}, check: func(port api.Port) bool {
			return port.Name == "Guest Room" && port.Profile == "All"
		}},
		{name: "PoE off", device: "Core Switch", idx: 10, patch: api.PortPatch{PoEMode: new(api.PoEOff)}, check: func(port api.Port) bool {
			return port.PoEMode == api.PoEOff && !port.PoEActive && port.PoEWatts == 0 && port.Name == "Camera Driveway"
		}},
		{name: "disable", device: "Core Switch", idx: 6, patch: api.PortPatch{Enabled: new(false)}, check: func(port api.Port) bool {
			return !port.Enabled && !port.Up && port.Name == "TV Living Room"
		}},
		{name: "enable a port disabled by forwarding", device: "Garage Switch", idx: 7, patch: api.PortPatch{Enabled: new(true)}, check: func(port api.Port) bool {
			return port.Enabled && port.Name == "Old Printer"
		}},
		{name: "enable a port disabled by profile", device: "Core Switch", idx: 23, patch: api.PortPatch{Enabled: new(true)}, check: func(port api.Port) bool {
			return port.Enabled && port.Profile == "All" && port.Name == "Spare"
		}},
		{name: "profile and native network by name", device: "Core Switch", idx: 8, patch: api.PortPatch{Profile: new("Trusted"), NativeNetwork: new("Servers")}, check: func(port api.Port) bool {
			return port.Profile == "Trusted" && port.NativeNetwork == "Servers" && port.Name == "Port 8"
		}},
		{name: "everything at once", device: "Office Switch", idx: 7, patch: api.PortPatch{
			Name: new("Lab Bench"), PoEMode: new(api.PoEAuto), Enabled: new(true), Profile: new("IoT"), NativeNetwork: new("IoT"),
		}, check: func(port api.Port) bool {
			return port.Name == "Lab Bench" && port.PoEMode == api.PoEAuto && port.Enabled && port.Profile == "IoT" && port.NativeNetwork == "IoT"
		}},
		{name: "unknown profile", device: "Core Switch", idx: 9, patch: api.PortPatch{Profile: new("Nope")}, problem: `There is no port profile named "Nope".`, advice: `"All", "Disabled", "IoT", "Trunk", "Trusted"`},
		{name: "unknown network", device: "Core Switch", idx: 9, patch: api.PortPatch{NativeNetwork: new("Nope")}, problem: `There is no network named "Nope".`, advice: `"Default", "Guest", "IoT"`},
		{name: "PoE on a port without PoE", device: "Core Switch", idx: 26, patch: api.PortPatch{PoEMode: new(api.PoEAuto)}, problem: `Port 26 of device "Core Switch" cannot supply PoE.`, advice: "unifi ports get"},
		{name: "PoE off on a port without PoE is fine", device: "Core Switch", idx: 26, patch: api.PortPatch{PoEMode: new(api.PoEOff)}, check: func(port api.Port) bool { return port.Name == "NAS" }},
		{name: "invalid PoE mode", device: "Core Switch", idx: 9, patch: api.PortPatch{PoEMode: new(api.PoEMode("turbo"))}, problem: `"turbo" is not a PoE mode.`, advice: "auto, off, passthrough or passv24"},
		{name: "unknown port", device: "Core Switch", idx: 99, patch: api.PortPatch{Name: new("x")}, problem: `Device "Core Switch" has no port 99.`, advice: "between 1 and 26"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fixture := newFixture(t)
			before := fixture.device(tc.device)

			err := fixture.client.SetPort(t.Context(), fixture.site, before, tc.idx, tc.patch)
			after := fixture.device(tc.device)

			if tc.problem != "" {
				requireAdvice(t, err, tc.problem, tc.advice)

				if !slices.Equal(before.Ports, after.Ports) {
					t.Errorf("a rejected patch changed the ports")
				}

				return
			}

			if err != nil {
				t.Fatalf("SetPort() error = %v", err)
			}

			if !tc.check(port(t, after, tc.idx)) {
				t.Errorf("port after = %+v", port(t, after, tc.idx))
			}

			for index, other := range after.Ports {
				if other.Idx == tc.idx {
					continue
				}

				if other != before.Ports[index] {
					t.Errorf("port %d changed although only port %d was patched:\n%+v\n%+v", other.Idx, tc.idx, before.Ports[index], other)
				}
			}
		})
	}

	t.Run("fields the client does not model survive a patch", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)
		core := fixture.device("Core Switch")
		realistic := map[string]any{
			"port_idx": 12, "name": "Intercom", "autoneg": true, "dot1x_ctrl": "force_authorized", "forward": "customize",
			"isolation": false, "native_networkconf_id": "", "poe_mode": "auto", "port_security_enabled": true,
			"port_security_mac_address": []any{"02:aa:bb:cc:dd:ee"}, "setting_preference": "manual", "stp_port_mode": true,
			"tagged_vlan_mgmt": "block_all", "voice_networkconf_id": "", "egress_rate_limit_kbps": 10000, "storm_ctrl": map[string]any{"bcast": 2.5},
		}

		before := rawOverrides(t, fixture, core.MAC)
		before[slices.IndexFunc(before, func(override map[string]any) bool { return override["port_idx"] == float64(12) })] = realistic
		putOverrides(t, fixture, core.LegacyID, before)

		stored := rawOverrides(t, fixture, core.MAC)

		for _, patched := range []int{12, 9, 14} {
			if err := fixture.client.SetPort(t.Context(), fixture.site, core, patched, api.PortPatch{Name: new("Renamed")}); err != nil {
				t.Fatalf("SetPort(%d) error = %v", patched, err)
			}
		}

		after := rawOverrides(t, fixture, core.MAC)
		if len(after) != len(stored)+1 {
			t.Fatalf("got %d overrides, want the %d existing ones and one new", len(after), len(stored))
		}

		for _, want := range stored {
			index := slices.IndexFunc(after, func(override map[string]any) bool { return override["port_idx"] == want["port_idx"] })
			if index < 0 {
				t.Fatalf("the override of port %v is gone", want["port_idx"])
			}

			if want["port_idx"] == float64(12) || want["port_idx"] == float64(9) {
				want["name"] = "Renamed"
			}

			if !reflect.DeepEqual(after[index], want) {
				t.Errorf("override of port %v =\n%v, want\n%v", want["port_idx"], after[index], want)
			}
		}
	})

	t.Run("works with a device known only by MAC", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)
		bare := api.Device{Name: "Core Switch", MAC: "02-15-6D-00-01-02"}

		if err := fixture.client.SetPort(t.Context(), fixture.site, bare, 9, api.PortPatch{Name: new("By MAC")}); err != nil {
			t.Fatalf("SetPort() error = %v", err)
		}

		if got := port(t, fixture.device("Core Switch"), 9).Name; got != "By MAC" {
			t.Errorf("port name = %q", got)
		}
	})

	t.Run("needs the internal API", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)
		device := fixture.device("Core Switch")
		fixture.mock.InjectFailure("/api/", http.StatusNotFound)

		err := fixture.client.SetPort(t.Context(), fixture.site, device, 9, api.PortPatch{Name: new("x")})
		requireAdvice(t, err, `The port configuration of device "Core Switch" cannot be read.`, "internal API")
	})

	t.Run("a view-only key is told so", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)
		viewer := fixture.newClient(mockcontroller.DefaultReadOnlyAPIKey)

		err := viewer.SetPort(t.Context(), fixture.site, fixture.device("Core Switch"), 9, api.PortPatch{Name: new("x")})
		requireAdvice(t, err, "The API key is not allowed to do this.", "write access")
	})
}

func TestCyclePort(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		failPrefix  string
		failStatus  int
		idx         int
		wantProblem string
	}{
		{name: "official API", idx: 9},
		{name: "falls back to the internal API on 404", failPrefix: "/integration/v1/sites/%s/devices/", failStatus: http.StatusNotFound, idx: 9},
		{name: "does not fall back on 500", failPrefix: "/integration/v1/sites/%s/devices/", failStatus: http.StatusInternalServerError, idx: 9, wantProblem: "cannot be power-cycled"},
		{name: "port without PoE", idx: 26, wantProblem: "cannot be power-cycled"},
		{name: "unknown port falls back and fails", idx: 99, wantProblem: "cannot be power-cycled"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fixture := newFixture(t)
			device := fixture.device("Core Switch")

			if tc.failPrefix != "" {
				fixture.mock.InjectFailure(strings.Replace(tc.failPrefix, "%s", fixture.site.ID, 1), tc.failStatus)
			}

			err := fixture.client.CyclePort(t.Context(), fixture.site, device, tc.idx)
			if tc.wantProblem != "" {
				requireAdvice(t, err, tc.wantProblem, "unifi ports get")

				if len(fixture.mock.Actions()) != 0 {
					t.Errorf("a failed power cycle was recorded: %+v", fixture.mock.Actions())
				}

				return
			}

			if err != nil {
				t.Fatalf("CyclePort() error = %v", err)
			}

			want := mockcontroller.Action{Site: "default", Command: "power-cycle", MAC: device.MAC, PortIdx: tc.idx, Admin: "admin"}
			if got := lastCommand(t, fixture.mock); got != want {
				t.Errorf("recorded %+v, want %+v", got, want)
			}
		})
	}
}

func TestDeviceAction(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		device      string
		action      api.DeviceAction
		failPrefix  string
		wantCommand string
		check       func(t *testing.T, fixture *fixture)
		wantProblem string
	}{
		{name: "restart through the official API", device: "Office Switch", action: api.DeviceActionRestart, wantCommand: "restart", check: func(t *testing.T, fixture *fixture) {
			if uptime := fixture.device("Office Switch").Uptime; uptime != 5*time.Second {
				t.Errorf("uptime = %s after a restart, want the 5 s of a device that just came back", uptime)
			}
		}},
		{name: "restart falls back to the internal API", device: "Office Switch", action: api.DeviceActionRestart, failPrefix: "/integration/v1/sites/%s/devices/", wantCommand: "restart"},
		{name: "adopt", device: "USW Flex Mini", action: api.DeviceActionAdopt, wantCommand: "adopt", check: func(t *testing.T, fixture *fixture) {
			if state := fixture.device("USW Flex Mini").State; state != api.DeviceOnline {
				t.Errorf("state = %s after adoption", state)
			}
		}},
		{name: "upgrade", device: "Office Switch", action: api.DeviceActionUpgrade, wantCommand: "upgrade", check: func(t *testing.T, fixture *fixture) {
			if device := fixture.device("Office Switch"); device.Version != "2.1.8" || device.Upgradable {
				t.Errorf("after upgrade: %+v", device)
			}
		}},
		{name: "locate", device: "AP Office", action: api.DeviceActionLocate, wantCommand: "set-locate"},
		{name: "unlocate", device: "AP Office", action: api.DeviceActionUnlocate, wantCommand: "unset-locate"},
		{name: "forget", device: "AP Garden", action: api.DeviceActionForget, wantCommand: "delete-device", check: func(t *testing.T, fixture *fixture) {
			if len(fixture.devices()) != 8 {
				t.Errorf("the forgotten device is still listed")
			}
		}},
		{name: "unsupported action", device: "AP Office", action: api.DeviceAction("explode"), wantProblem: `The device action "explode" is not supported.`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fixture := newFixture(t)
			device := fixture.device(tc.device)

			if tc.failPrefix != "" {
				fixture.mock.InjectFailure(strings.Replace(tc.failPrefix, "%s", fixture.site.ID, 1), http.StatusNotFound)
			}

			err := fixture.client.DeviceAction(t.Context(), fixture.site, device, tc.action)
			if tc.wantProblem != "" {
				requireAdvice(t, err, tc.wantProblem, "restart, adopt, forget")

				return
			}

			if err != nil {
				t.Fatalf("DeviceAction() error = %v", err)
			}

			if got := lastCommand(t, fixture.mock); got.Command != tc.wantCommand || got.MAC != device.MAC {
				t.Errorf("recorded %+v, want command %q for %s", got, tc.wantCommand, device.MAC)
			}

			fixture.mock.ClearFailures()

			if tc.check != nil {
				tc.check(t, fixture)
			}
		})
	}

	t.Run("unknown device", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)
		ghost := api.Device{Name: "Ghost", MAC: "02:00:00:00:00:00"}

		err := fixture.client.DeviceAction(t.Context(), fixture.site, ghost, api.DeviceActionAdopt)
		requireAdvice(t, err, "The controller does not know this device.", "unifi devices get")
	})
}

func TestClientAction(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		client      string
		action      api.ClientAction
		wantCommand string
		check       func(t *testing.T, fixture *fixture)
		wantProblem string
		wantAdvice  string
	}{
		{name: "block", client: "Kindle", action: api.ClientActionBlock, wantCommand: "block-sta", check: func(t *testing.T, fixture *fixture) {
			if kindle := fixture.clientNamed("Kindle"); !kindle.Blocked || kindle.Online {
				t.Errorf("after block: %+v", kindle)
			}
		}},
		{name: "unblock", client: "Unknown ESP Device", action: api.ClientActionUnblock, wantCommand: "unblock-sta", check: func(t *testing.T, fixture *fixture) {
			if device := fixture.clientNamed("Unknown ESP Device"); device.Blocked || !device.Online {
				t.Errorf("after unblock: %+v", device)
			}
		}},
		{name: "reconnect", client: "Kindle", action: api.ClientActionReconnect, wantCommand: "kick-sta"},
		{name: "forget", client: "Kindle", action: api.ClientActionForget, wantCommand: "forget-sta", check: func(t *testing.T, fixture *fixture) {
			if len(fixture.clients()) != 47 {
				t.Errorf("the forgotten client is still listed")
			}
		}},
		{name: "VPN client without MAC", client: "Pixel 9 Pro (WireGuard)", action: api.ClientActionBlock, wantProblem: "has no MAC address", wantAdvice: "VPN"},
		{name: "unsupported action", client: "Kindle", action: api.ClientAction("hug"), wantProblem: `The client action "hug" is not supported.`, wantAdvice: "block, unblock"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fixture := newFixture(t)
			target := fixture.clientNamed(tc.client)

			err := fixture.client.ClientAction(t.Context(), fixture.site, target, tc.action)
			if tc.wantProblem != "" {
				requireAdvice(t, err, tc.wantProblem, tc.wantAdvice)

				return
			}

			if err != nil {
				t.Fatalf("ClientAction() error = %v", err)
			}

			if got := lastCommand(t, fixture.mock); got.Command != tc.wantCommand || got.MAC != target.MAC {
				t.Errorf("recorded %+v, want command %q for %s", got, tc.wantCommand, target.MAC)
			}

			if tc.check != nil {
				tc.check(t, fixture)
			}
		})
	}

	t.Run("unknown client", func(t *testing.T) {
		t.Parallel()

		fixture := newFixture(t)
		ghost := api.Client{Name: "Ghost", MAC: "02:00:00:00:00:00"}

		err := fixture.client.ClientAction(t.Context(), fixture.site, ghost, api.ClientActionBlock)
		requireAdvice(t, err, "The controller does not know this client.", "unifi clients get")
	})
}
