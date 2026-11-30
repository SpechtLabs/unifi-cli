package v1alpha1_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

func TestDeviceUptimeIsWholeSecondsInJSON(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		uptime time.Duration
		want   string
	}{
		{name: "days", uptime: 989 * time.Hour, want: `"uptimeSeconds":3560400`},
		{name: "fractions are cut", uptime: 1500 * time.Millisecond, want: `"uptimeSeconds":1`},
		{name: "zero", uptime: 0, want: `"uptimeSeconds":0`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			encoded, encodeErr := json.Marshal(api.Device{Name: "Core Switch", Uptime: tc.uptime})
			if encodeErr != nil {
				t.Fatalf("Marshal failed: %v", encodeErr)
			}

			if !strings.Contains(string(encoded), tc.want) {
				t.Errorf("the JSON lacks %s:\n%s", tc.want, encoded)
			}

			if strings.Contains(string(encoded), `"uptime":`) {
				t.Errorf("the JSON still has the unit-less uptime field:\n%s", encoded)
			}
		})
	}
}

func TestDeviceJSONRoundTrip(t *testing.T) {
	t.Parallel()

	device := api.Device{
		ID: "d1", Name: "Core Switch", Type: api.DeviceSwitch, State: api.DeviceOnline, Uptime: 41*24*time.Hour + 4*time.Hour,
		Uplink: &api.Uplink{DeviceName: "Gateway", PortIdx: 11},
		Ports:  []api.Port{{Idx: 1, Name: "NAS", Up: true}},
		Radios: []api.Radio{{Band: "5GHz", Channel: 44}},
	}

	// Devices are encoded both by value and inside slices and pointers.
	encoded, encodeErr := json.Marshal([]*api.Device{&device})
	if encodeErr != nil {
		t.Fatalf("Marshal failed: %v", encodeErr)
	}

	decoded := []api.Device{}
	if decodeErr := json.Unmarshal(encoded, &decoded); decodeErr != nil {
		t.Fatalf("Unmarshal failed: %v", decodeErr)
	}

	got := decoded[0]
	if got.Uptime != device.Uptime || got.Name != device.Name || got.Uplink == nil || got.Uplink.PortIdx != 11 ||
		len(got.Ports) != 1 || got.Ports[0].Name != "NAS" || len(got.Radios) != 1 {
		t.Errorf("round trip changed the device:\n got %+v\nwant %+v", got, device)
	}
}

func TestDeviceJSONKeepsFieldOrderAndOmitsEmpty(t *testing.T) {
	t.Parallel()

	encoded, encodeErr := json.Marshal(api.Device{ID: "d1", Name: "AP", Version: "8.0.62", Uptime: time.Minute})
	if encodeErr != nil {
		t.Fatalf("Marshal failed: %v", encodeErr)
	}

	text := string(encoded)

	version, uptime, cpu := strings.Index(text, `"version"`), strings.Index(text, `"uptimeSeconds"`), strings.Index(text, `"cpuPercent"`)
	if version >= uptime || uptime >= cpu {
		t.Errorf("uptimeSeconds is not where uptime was:\n%s", text)
	}

	for _, omitted := range []string{`"uplink"`, `"ports"`, `"radios"`, `"legacyId"`} {
		if strings.Contains(text, omitted) {
			t.Errorf("the JSON holds the empty field %s:\n%s", omitted, text)
		}
	}
}

func TestDeviceYAMLFormIsWholeSeconds(t *testing.T) {
	t.Parallel()

	form, marshalErr := api.Device{Name: "AP", Uptime: 90 * time.Second}.MarshalYAML()
	if marshalErr != nil {
		t.Fatalf("MarshalYAML failed: %v", marshalErr)
	}

	// The YAML form is the same value the JSON encoder gets.
	encoded, encodeErr := json.Marshal(form)
	if encodeErr != nil {
		t.Fatalf("Marshal failed: %v", encodeErr)
	}

	if !strings.Contains(string(encoded), `"uptimeSeconds":90`) {
		t.Errorf("the YAML form lacks the uptime in seconds:\n%s", encoded)
	}
}
