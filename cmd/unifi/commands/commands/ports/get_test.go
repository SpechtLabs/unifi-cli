package ports_test

import (
	"strings"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/ports"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

func TestGet(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		args     []string
		wantCode int
		wants    []string
		rejects  []string
	}{
		{
			name: "overview draws every device with ports",
			args: []string{"ports", "get"},
			wants: []string{
				"Dream Machine Pro Max", "3/11 up", "Core Switch", "18/26 up · PoE 68.9 W",
				"Garage Switch", "4/8 up · PoE 4.4 W", "Office Switch", "7/10 up · PoE 26.2 W", "uplink",
			},
			rejects: []string{"AP Office", "NAME"},
		},
		{
			name: "device shows the faceplate and every port",
			args: []string{"ports", "get", "Core Switch"},
			wants: []string{
				"18/26 up · PoE 68.9 W", "NAME", "STATUS", "SPEED", "POE", "PROFILE", "NETWORK", "CONNECTED TO",
				"Camera Driveway", "auto 5.3 W", "2.5 GbE", "100 FE", "Spare disabled", "Uplink UDM up ↑ 10 GbE", "NAS", "Servers",
			},
		},
		{
			name:  "wide adds the totals",
			args:  []string{"ports", "get", "Core Switch", "-o", "wide"},
			wants: []string{"CONNECTOR", "DUPLEX", "MAX", "SENT", "RECEIVED", "SFP+", "full"},
		},
		{
			name:    "only ports delivering power",
			args:    []string{"ports", "get", "Core Switch", "--poe"},
			wants:   []string{"AP Living Room", "auto 14.2 W", "Office Switch", "auto 38.5 W"},
			rejects: []string{"Home Assistant", "NAS  "},
		},
		{
			name:    "only ports without link",
			args:    []string{"ports", "get", "Core Switch", "--down"},
			wants:   []string{"Port 8", "Spare"},
			rejects: []string{"Home Assistant"},
		},
		{
			name:    "filter",
			args:    []string{"ports", "get", "Core Switch", "--filter", "profile=Trusted"},
			wants:   []string{"Printer", "Gaming PC"},
			rejects: []string{"Hue Bridge"},
		},
		{
			name:  "nothing matches",
			args:  []string{"ports", "get", "Core Switch", "--filter", "name=nothing"},
			wants: []string{"No ports match."},
		},
		{
			name:    "site-wide selection",
			args:    []string{"ports", "get", "--poe"},
			wants:   []string{"Core Switch", "Garage Switch", "Camera Garage", "Office Switch", "AP Office", "auto 17.8 W"},
			rejects: []string{"Dream Machine Pro Max ─"},
		},
		{
			name:  "one port by name",
			args:  []string{"ports", "get", "Core Switch", "nas"},
			wants: []string{"NAS", "port 26 of Core Switch", "SFP+", "10 GbE", "Servers", "Power over Ethernet", "Capable no"},
		},
		{
			name:  "one port by number, not by a name that contains the number",
			args:  []string{"ports", "get", "Core Switch", "5"},
			wants: []string{"Hue Bridge", "port 5 of Core Switch"},
		},
		{
			name:  "port delivering power",
			args:  []string{"port", "get", "Core Switch", "17"},
			wants: []string{"AP Living Room", "Mode auto", "Delivering 14.2 W"},
		},
		{
			name:  "uplink port",
			args:  []string{"ports", "get", "Garage Switch", "8"},
			wants: []string{"Uplink Core", "uplink"},
		},
		{
			name:     "device without ports",
			args:     []string{"ports", "get", "AP Office"},
			wantCode: 1,
			wants:    []string{`The device "AP Office" has no ports.`, "unifi ports get"},
		},
		{
			name:     "unknown port",
			args:     []string{"ports", "get", "Core Switch", "40"},
			wantCode: 1,
			wants:    []string{`The device "Core Switch" has no port 40; its ports are numbered 1 to 26.`},
		},
		{
			name:     "ambiguous port",
			args:     []string{"ports", "get", "Core Switch", "camera"},
			wantCode: 1,
			wants:    []string{`has no port named "camera"`, "Camera Front Door, Camera Driveway, Camera Backyard"},
		},
		{
			name:     "unknown device",
			args:     []string{"ports", "get", "toaster"},
			wantCode: 1,
			wants:    []string{`No device matches "toaster".`},
		},
		{
			name:     "unknown filter field",
			args:     []string{"ports", "get", "Core Switch", "--filter", "flavor=red"},
			wantCode: 1,
			wants:    []string{"flavor"},
		},
		{
			name:     "up and down exclude each other",
			args:     []string{"ports", "get", "--up", "--down"},
			wantCode: 1,
			wants:    []string{"up", "down"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := run(t, clitest.New(t), tc.args...)
			expect(t, result, tc.wantCode, tc.wants...)

			for _, reject := range tc.rejects {
				if strings.Contains(result.Stdout, reject) {
					t.Errorf("the output holds %q, which it should not:\n%s", reject, result.Stdout)
				}
			}
		})
	}
}

func TestGetStructured(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	var overview []ports.DevicePorts

	decode(t, run(t, env, "ports", "get", "-o", "json"), &overview)

	if len(overview) != 5 || overview[0].Device != "Dream Machine Pro Max" || overview[1].Device != "Core Switch" || len(overview[1].Ports) != 26 {
		t.Fatalf("unexpected overview: %d devices", len(overview))
	}

	var delivering []ports.DevicePorts

	decode(t, run(t, env, "ports", "get", "--poe", "-o", "json"), &delivering)

	if len(delivering) != 3 {
		t.Fatalf("--poe listed %d devices, want the 3 that deliver power", len(delivering))
	}

	for _, device := range delivering {
		for _, port := range device.Ports {
			if !port.PoEActive {
				t.Errorf("--poe listed port %d of %s, which delivers nothing", port.Idx, device.Device)
			}
		}
	}

	var all []api.Port

	decode(t, run(t, env, "ports", "get", "Core Switch", "-o", "json"), &all)

	if len(all) != 26 || all[25].Name != "NAS" || all[24].Uplink != true {
		t.Fatalf("unexpected port list of %d ports", len(all))
	}

	var up []api.Port

	decode(t, run(t, env, "ports", "get", "Core Switch", "--up", "-o", "json"), &up)

	if len(up) != 18 {
		t.Errorf("--up listed %d ports, want 18", len(up))
	}

	var one api.Port

	decode(t, run(t, env, "ports", "get", "Core Switch", "Camera Driveway", "-o", "json"), &one)

	if one.Idx != 10 || !one.PoEActive || one.NativeNetwork != "IoT" {
		t.Errorf("unexpected port: %+v", one)
	}

	expect(t, run(t, env, "ports", "get", "Core Switch", "NAS", "-o", "yaml"), 0, "idx: 26", "connector: SFP+")
}
