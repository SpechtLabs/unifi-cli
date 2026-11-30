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
				"Camera Driveway", "auto 5.3 W", "2.5 GbE", "100 FE", "Spare Disabled", "Uplink UDM Up ↑ 10 GbE", "NAS", "Servers",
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
			args:    []string{"ports", "get", "Core Switch", "--filter", `profile == "Trusted"`},
			wants:   []string{"Printer", "Gaming PC"},
			rejects: []string{"Hue Bridge"},
		},
		{
			name:    "a filter that leaves nothing says so in one line, without the faceplate",
			args:    []string{"ports", "get", "Core Switch", "--filter", `name == "nothing"`},
			wants:   []string{"No port of Core Switch matches the filter.", "`unifi ports get \"Core Switch\"`"},
			rejects: []string{"up · PoE", "NAME", "No ports match."},
		},
		{
			name:    "no port delivers power",
			args:    []string{"ports", "get", "Dream Machine Pro Max", "--poe"},
			wants:   []string{"No port of Dream Machine Pro Max is delivering PoE power."},
			rejects: []string{"3/11 up", "NAME"},
		},
		{
			name:    "no port is down",
			args:    []string{"ports", "get", "Office Switch", "--down", "--filter", "idx == 1"},
			wants:   []string{"No port of Office Switch matches the filter."},
			rejects: []string{"NAME"},
		},
		{
			name:    "a flag combined with another is the filter",
			args:    []string{"ports", "get", "Dream Machine Pro Max", "--poe", "--up"},
			wants:   []string{"No port of Dream Machine Pro Max matches the filter."},
			rejects: []string{"NAME"},
		},
		{
			name:    "nothing on the whole site",
			args:    []string{"ports", "get", "--filter", `name == "nothing"`},
			wants:   []string{"No port on this site matches the filter."},
			rejects: []string{"NAME"},
		},
		{
			name: "the PoE budget of the site, hungriest port first",
			args: []string{"ports", "get", "--poe"},
			wants: []string{
				"Core Switch 68.9 W in use across 6 ports", "DRAW", "18 Office Switch", "38.5 W", "17 AP Living Room",
				"Garage Switch 4.4 W in use across 1 port", "Camera Garage", "Office Switch 26.2 W in use across 3 ports", "17.8 W",
			},
			rejects: []string{"Dream Machine Pro Max", "╭"},
		},
		{
			name:    "a site-wide selection that is not the budget lists ports per device",
			args:    []string{"ports", "get", "--poe", "--up"},
			wants:   []string{"Core Switch", "Garage Switch", "Camera Garage", "auto 17.8 W", "STATUS"},
			rejects: []string{"DRAW"},
		},
		{
			name:    "a range of ports gives a table of those ports",
			args:    []string{"ports", "get", "Core Switch", "9-11,NAS"},
			wants:   []string{"NAME", "Camera Front Door", "Camera Driveway", "Camera Backyard", "NAS"},
			rejects: []string{"Intercom", "Home Assistant"},
		},
		{
			name:     "a range beyond the device",
			args:     []string{"ports", "get", "Core Switch", "20-40"},
			wantCode: 1,
			wants:    []string{"does not have all ports of the range 20-40", "numbered 1 to 26"},
		},
		{
			name:     "the filter has no short flag",
			args:     []string{"ports", "get", "Core Switch", "-f", "name=NAS"},
			wantCode: 1,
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
			wants:    []string{`"camera" matches 3 ports.`, "Camera Front Door, Camera Driveway, Camera Backyard", "the full name or the port number"},
		},
		{
			name:     "unknown device",
			args:     []string{"ports", "get", "toaster"},
			wantCode: 1,
			wants:    []string{`No device matches "toaster".`},
		},
		{
			name:     "unknown filter field",
			args:     []string{"ports", "get", "Core Switch", "--filter", `flavor == "red"`},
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

func TestGetSaysWhenNoPortIsDownOrUp(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	// The pending USW Flex Mini has no link on any port.
	expect(t, run(t, env, "ports", "get", "USW Flex Mini", "--up"), 0, "No port of USW Flex Mini is up.")

	// Structured output stays an empty list, whatever the wording for people.
	var none []api.Port

	decode(t, run(t, env, "ports", "get", "USW Flex Mini", "--up", "-o", "json"), &none)

	if len(none) != 0 {
		t.Errorf("--up listed %d ports of a device without link", len(none))
	}
}

func TestPoEOffIsReflectedInTheListing(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	expect(t, run(t, env, "ports", "poe", "Garage Switch", "Camera Garage", "off", "--yes"), 0, "Turned PoE off")
	expect(t, run(t, env, "ports", "get", "Garage Switch", "--poe"), 0, "No port of Garage Switch is delivering PoE power.")

	var after api.Port

	decode(t, run(t, env, "ports", "get", "Garage Switch", "2", "-o", "json"), &after)

	if after.Up || after.PoEActive || after.PoEWatts != 0 || after.PoEMode != api.PoEOff {
		t.Errorf("the port still looks powered after PoE off: %+v", after)
	}
}

func TestPoEBudgetStructured(t *testing.T) {
	t.Parallel()

	var budget []ports.DevicePorts

	decode(t, run(t, clitest.New(t), "ports", "get", "--poe", "-o", "json"), &budget)

	if len(budget) != 3 || budget[0].Device != "Core Switch" {
		t.Fatalf("budget = %d devices, want the 3 that deliver power, the core switch first", len(budget))
	}

	core := budget[0]
	if core.PoEWatts < 68.8 || core.PoEWatts > 69 {
		t.Errorf("the core switch delivers %v W, want 68.9", core.PoEWatts)
	}

	for index := 1; index < len(core.Ports); index++ {
		if core.Ports[index].PoEWatts > core.Ports[index-1].PoEWatts {
			t.Errorf("port %d draws more than the port listed before it; want the hungriest first", core.Ports[index].Idx)
		}
	}

	if core.Ports[0].Idx != 18 {
		t.Errorf("the hungriest port of the core switch is %d, want 18", core.Ports[0].Idx)
	}
}

func TestRangeOfPortsStructured(t *testing.T) {
	t.Parallel()

	var listed []api.Port

	decode(t, run(t, clitest.New(t), "ports", "get", "Core Switch", "5,7-8", "-o", "json"), &listed)

	if len(listed) != 3 || listed[0].Idx != 5 || listed[1].Idx != 7 || listed[2].Idx != 8 {
		t.Errorf("listed = %+v, want ports 5, 7 and 8", listed)
	}
}

func TestTheReviewedCrashIsAHumaneError(t *testing.T) {
	t.Parallel()

	// This input once panicked with "makeslice: cap out of range".
	for _, verb := range [][]string{
		{"ports", "enable", "Core Switch", "1-9000000000000000000"},
		{"ports", "get", "Core Switch", "1-9000000000000000000"},
		{"ports", "poe", "Core Switch", "1-9000000000000000000", "off"},
	} {
		expect(t, run(t, clitest.New(t), verb...), 1, "does not have all ports of the range 1-9000000000000000000", "numbered 1 to 26")
	}
}
