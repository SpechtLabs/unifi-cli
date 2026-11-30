package mockcontroller_test

import (
	"net/http"
	"strings"
	"testing"
)

// MAC addresses of the devices the link tests act on.
const (
	livingRoomMAC = "02:15:6d:00:01:11"
	meshMAC       = "02:15:6d:00:01:13"
	officeAPMAC   = "02:15:6d:00:01:12"
)

// Legacy device states.
const (
	deviceOffline = float64(0)
	deviceOnline  = float64(1)
)

// overridePort rewrites one field of a port override of the core switch,
// the way a controller UI saves a port.
func (harness *harness) overridePort(idx float64, field string, value any) {
	harness.t.Helper()

	device := harness.legacyDevice(coreMAC)
	overrides := device["port_overrides"].([]any)

	for _, raw := range overrides {
		if override := raw.(map[string]any); override["port_idx"] == idx {
			override[field] = value
		}
	}

	harness.admin(http.MethodPut, legacy+"/rest/device/"+device["_id"].(string), map[string]any{"port_overrides": overrides})
}

// activeClient returns the named client from the list of connected clients.
func (harness *harness) activeClient(name string) map[string]any {
	harness.t.Helper()

	clients := harness.data(http.MethodGet, legacy+"/stat/sta", nil)
	if client := find(clients, "name", name); client != nil {
		return client
	}

	return find(clients, "hostname", name)
}

// logged reports whether the system log holds a message. The log carries
// templates such as "{DEVICE} was disconnected." with their parameters.
func (harness *harness) logged(message string) bool {
	harness.t.Helper()

	for _, entry := range harness.data(http.MethodPost, root+"/v2/api/site/default/system-log/all", map[string]any{"pageSize": 1000}) {
		rendered, _ := entry["message_raw"].(string)

		parameters, _ := entry["parameters"].(map[string]any)
		for key, raw := range parameters {
			if parameter, isObject := raw.(map[string]any); isObject {
				name, _ := parameter["name"].(string)
				rendered = strings.ReplaceAll(rendered, "{"+key+"}", name)
			}
		}

		if rendered == message {
			return true
		}
	}

	return false
}

func TestPoEOffTakesThePoweredDeviceDown(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)

	if port := portOf(t, harness.legacyDevice(coreMAC), 17); port["up"] != true || port["poe_power"] != "14.22" || port["poe_good"] != true {
		t.Fatalf("port 17 before = %v", port)
	}

	harness.overridePort(17, "poe_mode", "off")

	port := portOf(t, harness.legacyDevice(coreMAC), 17)

	cases := []struct {
		field string
		want  any
	}{
		{field: "poe_mode", want: "off"},
		{field: "poe_power", want: "0.00"},
		{field: "poe_enable", want: false},
		{field: "poe_good", want: false},
		{field: "up", want: false},
		{field: "speed", want: float64(0)},
	}

	for _, tc := range cases {
		if got := port[tc.field]; got != tc.want {
			t.Errorf("port 17 %s = %v, want %v", tc.field, got, tc.want)
		}
	}

	if state := harness.legacyDevice(livingRoomMAC)["state"]; state != deviceOffline {
		t.Errorf("the access point powered by port 17 has state %v, want offline", state)
	}

	// The mesh access point reaches the network through the one that lost
	// power; an access point elsewhere is not affected.
	if state := harness.legacyDevice(meshMAC)["state"]; state != deviceOffline {
		t.Errorf("the mesh access point behind it has state %v, want offline", state)
	}

	if state := harness.legacyDevice(officeAPMAC)["state"]; state != deviceOnline {
		t.Errorf("an unrelated access point has state %v, want online", state)
	}

	if client := harness.activeClient("iPad Air"); client != nil {
		t.Errorf("a client of the dark access point is still listed as connected: %v", client["name"])
	}

	for _, message := range []string{"AP Living Room was disconnected.", "AP Hallway Mesh was disconnected."} {
		if !harness.logged(message) {
			t.Errorf("the system log lacks %q", message)
		}
	}

	t.Run("auto restores it", func(t *testing.T) {
		harness.overridePort(17, "poe_mode", "auto")

		restored := portOf(t, harness.legacyDevice(coreMAC), 17)
		if restored["up"] != true || restored["poe_power"] != "14.22" || restored["poe_good"] != true {
			t.Errorf("port 17 after auto = %v", restored)
		}

		accessPoint := harness.legacyDevice(livingRoomMAC)
		if accessPoint["state"] != deviceOnline || accessPoint["uptime"] != float64(0) {
			t.Errorf("the access point is in state %v with uptime %v, want online and freshly booted", accessPoint["state"], accessPoint["uptime"])
		}

		if state := harness.legacyDevice(meshMAC)["state"]; state != deviceOnline {
			t.Errorf("the mesh access point has state %v, want online", state)
		}

		if harness.activeClient("iPad Air") == nil {
			t.Errorf("the client of the access point did not come back")
		}

		if !harness.logged("AP Living Room reconnected.") {
			t.Errorf("the system log lacks the reconnect")
		}
	})
}

func TestPoEOffDropsThePoweredClient(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)

	if harness.activeClient("Camera Front Door") == nil {
		t.Fatalf("the camera is not connected to begin with")
	}

	harness.overridePort(9, "poe_mode", "off")

	if harness.activeClient("Camera Front Door") != nil {
		t.Errorf("the camera is still connected although its port supplies no power")
	}

	if harness.activeClient("Camera Driveway") == nil {
		t.Errorf("the camera on the next port was dropped too")
	}

	if !harness.logged("Camera Front Door disconnected from port 9 of Core Switch.") {
		t.Errorf("the system log lacks the disconnect")
	}

	harness.overridePort(9, "poe_mode", "auto")

	if harness.activeClient("Camera Front Door") == nil {
		t.Errorf("the camera did not come back with the power")
	}
}

func TestPoEOffLeavesSelfPoweredDevicesAlone(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)

	// Port 1 can supply power, but the server on it draws none.
	harness.overridePort(1, "poe_mode", "off")

	if port := portOf(t, harness.legacyDevice(coreMAC), 1); port["up"] != true {
		t.Errorf("port 1 lost its link although nothing on it is PoE powered: %v", port)
	}

	if harness.activeClient("Home Assistant") == nil {
		t.Errorf("a self-powered client was dropped")
	}
}

func TestDisablingAPortCutsWhatHangsOnIt(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	harness.overridePort(18, "forward", "disabled")

	if port := portOf(t, harness.legacyDevice(coreMAC), 18); port["up"] != false || port["enable"] != false || port["poe_power"] != "0.00" {
		t.Errorf("port 18 after disabling = %v", port)
	}

	office := harness.legacyDevice(officeMAC)
	if office["state"] != deviceOffline {
		t.Errorf("the switch behind the disabled port has state %v, want offline", office["state"])
	}

	if port := portOf(t, office, 2); port["up"] != false {
		t.Errorf("a port of the unreachable switch still reports link: %v", port)
	}

	// Everything behind that switch is gone with it.
	if state := harness.legacyDevice(officeAPMAC)["state"]; state != deviceOffline {
		t.Errorf("the access point behind the switch has state %v, want offline", state)
	}

	if harness.activeClient("Workstation") != nil {
		t.Errorf("a wired client of the unreachable switch is still connected")
	}

	if !harness.logged("Office Switch was disconnected.") {
		t.Errorf("the system log lacks the disconnect of the switch")
	}

	harness.overridePort(18, "forward", "all")

	if state := harness.legacyDevice(officeMAC)["state"]; state != deviceOnline {
		t.Errorf("the switch has state %v after enabling the port, want online", state)
	}

	if state := harness.legacyDevice(officeAPMAC)["state"]; state != deviceOnline {
		t.Errorf("the access point has state %v after enabling the port, want online", state)
	}

	if harness.activeClient("Workstation") == nil {
		t.Errorf("the wired client did not come back")
	}
}

func TestPowerCycleRestoresAtOnce(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	harness.admin(http.MethodPost, legacy+"/cmd/devmgr", map[string]any{"cmd": "power-cycle", "mac": coreMAC, "port_idx": 17})

	accessPoint := harness.legacyDevice(livingRoomMAC)
	if accessPoint["state"] != deviceOnline {
		t.Errorf("the access point has state %v right after the power cycle, want online", accessPoint["state"])
	}

	if accessPoint["uptime"] != float64(0) {
		t.Errorf("the access point has uptime %v, want a fresh boot", accessPoint["uptime"])
	}

	if port := portOf(t, harness.legacyDevice(coreMAC), 17); port["up"] != true || port["poe_power"] != "14.22" {
		t.Errorf("port 17 after the power cycle = %v", port)
	}

	if !harness.logged("AP Living Room reconnected after a power cycle.") {
		t.Errorf("the system log lacks the reconnect")
	}
}

func TestLinkChangesAreDeterministic(t *testing.T) {
	t.Parallel()

	logs := make([]string, 0, 2)

	for range 2 {
		harness := newHarness(t)
		harness.overridePort(17, "poe_mode", "off")
		harness.overridePort(18, "forward", "disabled")
		harness.overridePort(17, "poe_mode", "auto")

		logs = append(logs, string(harness.admin(http.MethodPost, root+"/v2/api/site/default/system-log/all", map[string]any{"pageSize": 1000})))
	}

	if logs[0] != logs[1] {
		t.Errorf("the same changes produced two different system logs")
	}
}
