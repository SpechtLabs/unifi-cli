package devices_test

import (
	"strings"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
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
			name:  "lists every device with its state",
			args:  []string{"devices", "get"},
			wants: []string{"NAME", "UPLINK", "Dream Machine Pro Max", "Gateway", "Core Switch", "USW Pro Max 24 PoE", "AP Garden", "Offline", "Pending", "Core Switch #18"},
		},
		{
			name:    "marks devices with an update",
			args:    []string{"devices", "get", "Office Switch"},
			wants:   []string{"2.1.6 ↑"},
			rejects: []string{"Core Switch  "},
		},
		{
			name:  "wide adds the firmware target",
			args:  []string{"devices", "get", "--output", "wide"},
			wants: []string{"MAC", "CPU", "MEMORY", "TRAFFIC", "UPDATE", "02:15:6d:00:01:03", "2.1.8"},
		},
		{
			name:    "type shortcut",
			args:    []string{"devices", "get", "--type", "ap"},
			wants:   []string{"AP Living Room", "AP Office"},
			rejects: []string{"Core Switch  ", "Gateway"},
		},
		{
			name:    "offline shortcut",
			args:    []string{"devices", "get", "--offline"},
			wants:   []string{"AP Garden"},
			rejects: []string{"AP Office"},
		},
		{
			name:    "upgradable shortcut",
			args:    []string{"devices", "get", "--upgradable"},
			wants:   []string{"Office Switch"},
			rejects: []string{"Garage Switch"},
		},
		{
			name:    "pending shortcut",
			args:    []string{"devices", "get", "--pending"},
			wants:   []string{"USW Flex Mini"},
			rejects: []string{"Office Switch"},
		},
		{
			name:    "filter and limit",
			args:    []string{"devices", "get", "--filter", `type == "switch"`, "--sort", "name", "--limit", "2"},
			wants:   []string{"Core Switch", "Garage Switch"},
			rejects: []string{"Office Switch", "Gateway"},
		},
		{
			name:  "aliases",
			args:  []string{"device", "ls", "--type", "gateway"},
			wants: []string{"Dream Machine Pro Max"},
		},
		{
			name:     "a negative limit",
			args:     []string{"devices", "get", "--limit", "-1"},
			wantCode: 1,
			wants:    []string{"`--limit -1` is not a number of devices."},
		},
		{
			name:     "the filter has no short flag",
			args:     []string{"devices", "get", "-f", "type=switch"},
			wantCode: 1,
		},
		{
			name:     "unknown type",
			args:     []string{"devices", "get", "--type", "toaster"},
			wantCode: 1,
			wants:    []string{`"toaster" is not a device type.`, "gateway, switch, ap"},
		},
		{
			name:     "unknown sort key",
			args:     []string{"devices", "get", "--sort", "flavor"},
			wantCode: 1,
			wants:    []string{`Devices cannot be sorted by "flavor".`, "Use one of"},
		},
		{
			name:     "unknown device",
			args:     []string{"devices", "get", "toaster"},
			wantCode: 1,
			wants:    []string{`No device matches "toaster".`, "unifi devices get"},
		},
		{
			name:     "ambiguous device",
			args:     []string{"devices", "get", "switch"},
			wantCode: 1,
			wants:    []string{`"switch" matches 3 devices.`, "Core Switch"},
		},
		{
			name:     "too many arguments",
			args:     []string{"devices", "get", "a", "b"},
			wantCode: 1,
			wants:    []string{"`unifi devices get` takes at most one argument"},
		},
		{
			name:     "mistyped verb",
			args:     []string{"devices", "reboot"},
			wantCode: 1,
			wants:    []string{`"reboot" is not a command of ` + "`unifi devices`"},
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

	var all []api.Device

	decode(t, run(t, env, "devices", "get", "--output", "json"), &all)

	if len(all) != 9 {
		t.Fatalf("listed %d devices, want 9", len(all))
	}

	if all[0].Type != api.DeviceGateway {
		t.Errorf("the first device is a %q, want the gateway first", all[0].Type)
	}

	var one api.Device

	decode(t, run(t, env, "devices", "get", "core switch", "-o", "json"), &one)

	if one.Name != "Core Switch" || len(one.Ports) != 26 || one.Uplink == nil || one.Uplink.PortIdx != 11 {
		t.Errorf("unexpected device: name %q, %d ports, uplink %+v", one.Name, len(one.Ports), one.Uplink)
	}

	yaml := run(t, env, "devices", "get", "--offline", "-o", "yaml")
	expect(t, yaml, 0, "name: AP Garden", "state: OFFLINE")

	var pending []api.Device

	decode(t, run(t, env, "devices", "get", "--pending", "-o", "json"), &pending)

	if len(pending) != 1 || pending[0].State != api.DevicePendingAdoption {
		t.Errorf("--pending listed %+v, want the one pending device", pending)
	}
}

func TestUptimeIsWholeSecondsInBothMachineFormats(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	// The Core Switch has been up 41 days and 4 hours.
	const wantSeconds = "3556800"

	asJSON := run(t, env, "devices", "get", "Core Switch", "-o", "json")
	expect(t, asJSON, 0, `"uptimeSeconds": `+wantSeconds)

	asYAML := run(t, env, "devices", "get", "Core Switch", "-o", "yaml")
	expect(t, asYAML, 0, "uptimeSeconds: "+wantSeconds)

	for format, output := range map[string]string{"JSON": asJSON.Stdout, "YAML": asYAML.Stdout} {
		if strings.Contains(output, `"uptime":`) || strings.Contains(output, "\nuptime:") || strings.Contains(output, "h0m0s") {
			t.Errorf("the %s output still carries a unit-less or formatted uptime:\n%s", format, output)
		}
	}

	listed := run(t, env, "devices", "get", "--type", "ap", "-o", "yaml")
	expect(t, listed, 0, "uptimeSeconds: ", "radios:", "band: ")

	var one api.Device

	decode(t, asJSON, &one)

	if one.Uptime.Hours() != 41*24+4 {
		t.Errorf("the uptime read back from JSON is %s, want 988h", one.Uptime)
	}
}

func TestFilterByUptime(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		filter  string
		wants   []string
		rejects []string
	}{
		{name: "duration", filter: "uptime < 7d", wants: []string{"AP Hallway Mesh"}, rejects: []string{"Core Switch  "}},
		{name: "seconds", filter: "uptimeSeconds > 3000000", wants: []string{"Core Switch", "Dream Machine Pro Max"}, rejects: []string{"AP Hallway Mesh"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := run(t, clitest.New(t), "devices", "get", "--filter", `state == "ONLINE" && `+tc.filter)
			expect(t, result, 0, tc.wants...)

			for _, reject := range tc.rejects {
				if strings.Contains(result.Stdout, reject) {
					t.Errorf("the output holds %q, which it should not:\n%s", reject, result.Stdout)
				}
			}
		})
	}
}
