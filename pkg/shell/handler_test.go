package shell_test

import (
	"reflect"
	"strconv"
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	unifimocks "github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/shell"
)

func TestInterfaceCommands(t *testing.T) {
	cases := []struct {
		name    string
		enter   string
		line    string
		ports   []int
		patch   api.PortPatch
		output  string
		wantErr string
	}{
		{name: "description", enter: "int Core NAS", line: "description Storage box", ports: []int{3}, patch: api.PortPatch{Name: new("Storage box")}, output: `Core Switch port 3 (NAS): renamed to "Storage box".`},
		{name: "quoted description", enter: "int Core NAS", line: `description "Why? Because"`, ports: []int{3}, patch: api.PortPatch{Name: new("Why? Because")}},
		{name: "name is an alias", enter: "int Core NAS", line: "name Storage", ports: []int{3}, patch: api.PortPatch{Name: new("Storage")}},
		{name: "no description", enter: "int Core NAS", line: "no description", ports: []int{3}, patch: api.PortPatch{Name: new("Port 3")}, output: "name reset."},
		{name: "poe auto", enter: "int Core NAS", line: "poe auto", ports: []int{3}, patch: api.PortPatch{PoEMode: new(api.PoEAuto)}, output: "PoE auto."},
		{name: "poe off", enter: "int Core 2", line: "poe off", ports: []int{2}, patch: api.PortPatch{PoEMode: new(api.PoEOff)}, output: "Core Switch port 2 (AP Living Room): PoE off."},
		{name: "poe passthrough", enter: "int Core NAS", line: "poe passthrough", ports: []int{3}, patch: api.PortPatch{PoEMode: new(api.PoEPassthrough)}},
		{name: "poe 24v", enter: "int Core NAS", line: "poe 24v", ports: []int{3}, patch: api.PortPatch{PoEMode: new(api.PoE24V)}, output: "PoE 24v."},
		{name: "no poe", enter: "int Core 2", line: "no poe", ports: []int{2}, patch: api.PortPatch{PoEMode: new(api.PoEOff)}},
		{name: "poe on a port without poe", enter: "int Core 1", line: "poe auto", wantErr: "cannot deliver PoE"},
		{name: "shutdown", enter: "int Core NAS", line: "shutdown", ports: []int{3}, patch: api.PortPatch{Enabled: new(false)}, output: "shut down."},
		{name: "no shutdown", enter: "int Core Spare", line: "no shutdown", ports: []int{8}, patch: api.PortPatch{Enabled: new(true)}, output: "enabled."},
		{name: "profile", enter: "int Core NAS", line: "profile all", ports: []int{3}, patch: api.PortPatch{Profile: new("All")}, output: `profile "All".`},
		{name: "switchport profile", enter: "int Core NAS", line: "switchport profile Disabled", ports: []int{3}, patch: api.PortPatch{Profile: new("Disabled")}},
		{name: "unknown profile", enter: "int Core NAS", line: "profile Nope", wantErr: `There is no port profile "Nope".`},
		{name: "access vlan by name", enter: "int Core NAS", line: "switchport access vlan iot", ports: []int{3}, patch: api.PortPatch{NativeNetwork: new("IoT")}, output: `native network "IoT".`},
		{name: "access vlan by id", enter: "int Core NAS", line: "sw acc vlan 10", ports: []int{3}, patch: api.PortPatch{NativeNetwork: new("Trusted")}},
		{name: "unknown vlan", enter: "int Core NAS", line: "sw acc vlan 999", wantErr: "No network is named"},
		{name: "range applies to every port", enter: "int range Core 6-7", line: "shutdown", ports: []int{6, 7}, patch: api.PortPatch{Enabled: new(false)}, output: "Core Switch ports 6-7: shut down."},
		{name: "range with a non-poe port refuses", enter: "int range Core 1-2", line: "poe off", wantErr: "Port 1"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, backend := newShell(t)
			run(t, engine, "conf t", tc.enter)

			result := engine.Execute(t.Context(), tc.line)
			patches := calls(backend, unifimocks.MethodSetPort)

			if tc.wantErr != "" {
				if result.Err == nil {
					t.Fatalf("line %q succeeded:\n%s", tc.line, result.Output)
				}

				assertContains(t, result.Problem, tc.wantErr)

				if len(patches) != 0 {
					t.Errorf("a refused command sent %d patches", len(patches))
				}

				return
			}

			if result.Err != nil {
				t.Fatalf("line %q failed: %v", tc.line, result.Err)
			}

			if !result.Changed {
				t.Errorf("the result does not report a change")
			}

			if len(patches) != len(tc.ports) {
				t.Fatalf("SetPort calls = %d, want %d", len(patches), len(tc.ports))
			}

			for index, call := range patches {
				if call.PortIdx != tc.ports[index] || call.Device.Name != "Core Switch" || call.Site.Name != "Default" {
					t.Errorf("patch %d went to %s port %d on site %s", index, call.Device.Name, call.PortIdx, call.Site.Name)
				}

				wanted := tc.patch
				if tc.line == "no description" {
					wanted = api.PortPatch{Name: new("Port " + strconv.Itoa(tc.ports[index]))}
				}

				if !reflect.DeepEqual(call.PortPatch, wanted) {
					t.Errorf("patch %d = %+v, want %+v", index, call.PortPatch, wanted)
				}
			}

			assertContains(t, result.Output, tc.output)
		})
	}
}

func TestInterfaceErrors(t *testing.T) {
	cases := []struct {
		name string
		line string
		want []string
	}{
		{name: "unknown device", line: "interface Nowhere 1", want: []string{`No device matches "Nowhere".`, "show devices"}},
		{name: "unknown port", line: "interface Core 99", want: []string{`has no port matching "99"`, "show interfaces"}},
		{name: "device without ports", line: "interface AP Living Room 1", want: []string{"no port"}},
		{name: "range with a missing port", line: "interface range Core 7-9", want: []string{"has no port 9"}},
		{name: "malformed range", line: "interface range Core x-y", want: []string{"not a list of port numbers"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, _ := newShell(t)
			run(t, engine, "conf t")

			result := engine.Execute(t.Context(), tc.line)
			if result.Err == nil {
				t.Fatalf("line %q succeeded", tc.line)
			}

			assertContains(t, result.Problem, tc.want...)

			if engine.Mode() != shell.ModeConfig {
				t.Errorf("a failed command changed the mode to %s", engine.Mode())
			}
		})
	}
}

func TestPoECycle(t *testing.T) {
	engine, backend := newShell(t)
	run(t, engine, "conf t", "int Core 2")

	result := run(t, engine, "poe cycle")
	assertContains(t, result.Output, "PoE power-cycled.")

	cycles := calls(backend, unifimocks.MethodCyclePort)
	if len(cycles) != 1 || cycles[0].PortIdx != 2 {
		t.Errorf("CyclePort calls = %+v", cycles)
	}
}

func TestSetPortFailureIsExplained(t *testing.T) {
	engine, backend := newShell(t)
	run(t, engine, "conf t", "int Core NAS")

	backend.Controller.Err = failure("The device is offline.")

	result := engine.Execute(t.Context(), "poe auto")
	if result.Err == nil {
		t.Fatalf("the command succeeded although the controller failed")
	}

	assertContains(t, result.Problem, `% Port 3 of "Core Switch" could not be changed.`, "The device is offline.", "Try again later.")
}

func TestDeviceActions(t *testing.T) {
	cases := []struct {
		name    string
		setup   []string
		line    string
		answer  string
		action  api.DeviceAction
		confirm string
		output  string
	}{
		{name: "reload confirmed with enter", line: "reload Core Switch", answer: "", action: api.DeviceActionRestart, confirm: `Proceed with reload of "Core Switch"?`, output: "Core Switch is restarting."},
		{name: "reload confirmed with y", line: `reload "AP Living Room"`, answer: "y", action: api.DeviceActionRestart, confirm: "AP Living Room", output: "AP Living Room is restarting."},
		{name: "reload confirmed with YES", line: "reload Core", answer: "YES", action: api.DeviceActionRestart, confirm: "Core Switch"},
		{name: "reload declined", line: "reload Core", answer: "n", confirm: "Core Switch", output: "Canceled, nothing was changed."},
		{name: "reload declined with anything else", line: "reload Core", answer: "show devices", confirm: "Core Switch", output: "Canceled"},
		{name: "locate", line: "locate Core", action: api.DeviceActionLocate, output: "Core Switch is blinking."},
		{name: "locate off", line: "locate Core Switch off", action: api.DeviceActionUnlocate, output: "Core Switch stopped blinking."},
		{name: "upgrade confirmed", line: "upgrade Core", answer: "y", action: api.DeviceActionUpgrade, confirm: "from 7.2.123 to 7.3.83", output: "Core Switch is upgrading to 7.3.83."},
		{name: "upgrade without an update", line: "upgrade AP Living Room", output: "already runs the newest firmware"},
		{name: "reload in device mode", setup: []string{"conf t", "device Core"}, line: "reload", answer: "y", action: api.DeviceActionRestart, confirm: "Core Switch"},
		{name: "locate in device mode", setup: []string{"conf t", "device Core"}, line: "locate", action: api.DeviceActionLocate},
		{name: "locate off in device mode", setup: []string{"conf t", "device Core"}, line: "locate off", action: api.DeviceActionUnlocate},
		{name: "upgrade in device mode", setup: []string{"conf t", "device Core"}, line: "upgrade", answer: "", action: api.DeviceActionUpgrade, confirm: "Upgrade"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, backend := newShell(t)
			run(t, engine, tc.setup...)

			result := run(t, engine, tc.line)

			if tc.confirm != "" {
				if !engine.Pending() {
					t.Fatalf("the command did not ask for confirmation")
				}

				assertContains(t, result.Confirm, tc.confirm)
				assertContains(t, engine.Prompt().String(), tc.confirm, "[confirm]")

				if acted := calls(backend, unifimocks.MethodDeviceAction); len(acted) != 0 {
					t.Fatalf("the action ran before it was confirmed")
				}

				result = run(t, engine, tc.answer)
			}

			if engine.Pending() {
				t.Errorf("the confirmation is still pending")
			}

			acted := calls(backend, unifimocks.MethodDeviceAction)

			if tc.action == "" {
				if len(acted) != 0 {
					t.Errorf("an action ran: %+v", acted)
				}
			} else if len(acted) != 1 || acted[0].DeviceAction != tc.action {
				t.Errorf("device actions = %+v, want one %s", acted, tc.action)
			}

			assertContains(t, result.Output, tc.output)
		})
	}
}

func TestClientActions(t *testing.T) {
	cases := []struct {
		name   string
		setup  []string
		line   string
		client string
		action api.ClientAction
		output string
	}{
		{name: "block", line: "block nas", client: "nas", action: api.ClientActionBlock, output: "nas is blocked."},
		{name: "block by address", line: "block 192.168.10.21", client: "workstation", action: api.ClientActionBlock},
		{name: "unblock", line: "unblock Unknown Tablet", client: "Unknown Tablet", action: api.ClientActionUnblock, output: "Unknown Tablet is unblocked."},
		{name: "kick", line: `kick "Guest Laptop"`, client: "Guest Laptop", action: api.ClientActionReconnect, output: "will reconnect"},
		{name: "block in client mode", setup: []string{"conf t", "client Pixel 9"}, line: "block", client: "Pixel 9", action: api.ClientActionBlock},
		{name: "kick in client mode", setup: []string{"conf t", "client nas"}, line: "kick", client: "nas", action: api.ClientActionReconnect},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, backend := newShell(t)
			run(t, engine, tc.setup...)

			result := run(t, engine, tc.line)

			acted := calls(backend, unifimocks.MethodClientAction)
			if len(acted) != 1 || acted[0].ClientAction != tc.action || acted[0].Client.Name != tc.client {
				t.Fatalf("client actions = %+v, want %s on %s", acted, tc.action, tc.client)
			}

			assertContains(t, result.Output, tc.output)
		})
	}

	engine, _ := newShell(t)

	unknown := engine.Execute(t.Context(), "block nobody")
	if unknown.Err == nil {
		t.Fatalf("blocking an unknown client succeeded")
	}

	assertContains(t, unknown.Problem, `No client matches "nobody".`, "show clients")
}

func TestResourceEditing(t *testing.T) {
	engine, backend := newShell(t)
	run(t, engine, "conf t", "network IoT")

	staged := run(t, engine, "vlan 30")
	assertContains(t, staged.Output, "Staged: vlanId = 30 (1 pending")

	if staged.Changed {
		t.Errorf("staging reported a change on the controller")
	}

	run(t, engine, "set ipv4Configuration.subnet 192.168.30.0/24", "set isolationEnabled false", "disable", `set description "IoT things"`, "unset internetAccessEnabled")

	diff := run(t, engine, "diff")
	assertContains(t, diff.Output,
		`network "IoT"`,
		`+ description: "IoT things"`,
		"~ enabled: true -> false",
		"- internetAccessEnabled: true",
		`~ ipv4Configuration.subnet: "192.168.20.0/24" -> "192.168.30.0/24"`,
		"~ isolationEnabled: true -> false",
		"~ vlanId: 20 -> 30",
	)

	shown := run(t, engine, "show")
	assertContains(t, shown.Output, "kind: Network", "name: IoT", "vlanId: 30", "description: IoT things")

	if updates := calls(backend, unifimocks.MethodUpdateResource); len(updates) != 0 {
		t.Fatalf("staging already updated the controller")
	}

	committed := run(t, engine, "commit")
	assertContains(t, committed.Output, "~ vlanId: 20 -> 30", `Network "IoT" updated.`)

	updates := calls(backend, unifimocks.MethodUpdateResource)
	if len(updates) != 1 {
		t.Fatalf("UpdateResource calls = %d, want 1", len(updates))
	}

	sent := updates[0].Manifest
	if sent.Kind != resource.KindNetwork || sent.Metadata.Name != "IoT" || sent.Metadata.ID != "0e7a0000-0000-4000-8000-000000000020" {
		t.Errorf("sent manifest = %s %+v", sent.Kind, sent.Metadata)
	}

	wantSpec := map[string]any{
		"name": "IoT", "vlanId": int64(30), "management": "GATEWAY", "enabled": false, "isolationEnabled": false,
		"description": "IoT things", "ipv4Configuration": map[string]any{"subnet": "192.168.30.0/24"},
	}
	if !reflect.DeepEqual(sent.Spec, wantSpec) {
		t.Errorf("sent spec:\n got %#v\nwant %#v", sent.Spec, wantSpec)
	}

	if engine.Dirty() {
		t.Errorf("the edit is still dirty after commit")
	}

	again := run(t, engine, "commit")
	assertContains(t, again.Output, "Nothing to commit.")

	run(t, engine, "enable")

	if !engine.Dirty() {
		t.Errorf("enable did not stage a change")
	}
}

func TestResourceEditingErrors(t *testing.T) {
	cases := []struct {
		name  string
		enter string
		line  string
		want  string
	}{
		{name: "vlan out of range", enter: "network IoT", line: "vlan 5000", want: "not a VLAN ID"},
		{name: "vlan not a number", enter: "network IoT", line: "vlan blue", want: "not a VLAN ID"},
		{name: "unset a missing field", enter: "network IoT", line: "unset nothing.here", want: `no field "nothing.here"`},
		{name: "set below a value", enter: "network IoT", line: "set management.mode x", want: "is a value, not an object"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, _ := newShell(t)
			run(t, engine, "conf t", tc.enter)

			result := engine.Execute(t.Context(), tc.line)
			if result.Err == nil {
				t.Fatalf("line %q succeeded", tc.line)
			}

			assertContains(t, result.Problem, tc.want)

			if engine.Dirty() {
				t.Errorf("a failed command staged something")
			}
		})
	}

	engine, _ := newShell(t)
	run(t, engine, "conf t", "wifi Nordlicht")

	// vlan is a network command only.
	if result := engine.Execute(t.Context(), "vlan 30"); result.Err == nil {
		t.Errorf("`vlan` was accepted in wifi mode")
	}

	unknownKind := engine.Execute(t.Context(), "resource Widget x")
	if unknownKind.Err == nil {
		t.Fatalf("an unknown kind was accepted")
	}

	assertContains(t, unknownKind.Problem, `"Widget" is not a known kind.`, "Network")
}

func TestResourceCreateAbortAndDelete(t *testing.T) {
	engine, backend := newShell(t)

	entered := run(t, engine, "conf t", "network Lab")
	assertContains(t, entered.Output, `New network "Lab".`, "`abort` discards it")

	run(t, engine, "vlan 77", "abort")

	if creates := calls(backend, unifimocks.MethodCreateResource); len(creates) != 0 {
		t.Fatalf("an aborted object was created")
	}

	run(t, engine, "network Lab", "vlan 77", "set ipv4Configuration.subnet 10.77.0.0/24")

	created := run(t, engine, "exit")
	assertContains(t, created.Output, `network "Lab" (new)`, `+ name: "Lab"`, "+ vlanId: 77", `Network "Lab" created.`)

	creates := calls(backend, unifimocks.MethodCreateResource)
	if len(creates) != 1 {
		t.Fatalf("CreateResource calls = %d, want 1", len(creates))
	}

	wantSpec := map[string]any{"name": "Lab", "vlanId": int64(77), "ipv4Configuration": map[string]any{"subnet": "10.77.0.0/24"}}
	if sent := creates[0].Manifest; sent.Metadata.Name != "Lab" || sent.Metadata.ID != "" || !reflect.DeepEqual(sent.Spec, wantSpec) {
		t.Errorf("created manifest = %+v", sent)
	}

	listed := run(t, engine, "do show vlans")
	assertContains(t, listed.Output, "Lab", "77")

	asked := run(t, engine, "no network lab")
	assertContains(t, asked.Confirm, `Delete the network "Lab"?`)

	declined := run(t, engine, "no")
	assertContains(t, declined.Output, "Canceled")

	if deletes := calls(backend, unifimocks.MethodDeleteResource); len(deletes) != 0 {
		t.Fatalf("a declined delete ran")
	}

	run(t, engine, "no network Lab")

	deleted := run(t, engine, "y")
	assertContains(t, deleted.Output, `Network "Lab" deleted.`)

	if deletes := calls(backend, unifimocks.MethodDeleteResource); len(deletes) != 1 || deletes[0].Kind != resource.KindNetwork || deletes[0].ID == "" {
		t.Errorf("DeleteResource calls = %+v", deletes)
	}

	missing := engine.Execute(t.Context(), "no wifi Nothing")
	if missing.Err == nil {
		t.Fatalf("deleting a missing object succeeded")
	}

	assertContains(t, missing.Problem, `There is no WiFi network "Nothing".`)

	run(t, engine, "no resource PortProfile Trusted", "yes")

	if deletes := calls(backend, unifimocks.MethodDeleteResource); len(deletes) != 2 || deletes[1].Kind != resource.KindPortProfile {
		t.Errorf("generic delete calls = %+v", deletes)
	}
}

func TestSingletonKinds(t *testing.T) {
	engine, backend := newShell(t)
	run(t, engine, "conf t")

	created := engine.Execute(t.Context(), "resource Setting brandnew")
	if created.Err == nil {
		t.Fatalf("a setting was created")
	}

	assertContains(t, created.Problem, "cannot be created")

	deleted := engine.Execute(t.Context(), "no resource Setting mgmt")
	if deleted.Err == nil {
		t.Fatalf("a setting was offered for deletion")
	}

	assertContains(t, deleted.Problem, "cannot be deleted")

	run(t, engine, "resource Setting mgmt", "set led_enabled false", "commit")

	updates := calls(backend, unifimocks.MethodUpdateResource)
	if len(updates) != 1 || updates[0].Manifest.Spec["led_enabled"] != false {
		t.Errorf("setting update = %+v", updates)
	}
}

func TestShowCommands(t *testing.T) {
	cases := []struct {
		name  string
		setup []string
		line  string
		want  []string
		lacks []string
	}{
		{name: "clients", line: "show clients", want: []string{"NAME", "LINK", "nas", "wired", "5GHz", "blocked", "Core Switch #3", "5 clients"}},
		{name: "clients filtered to nothing", line: "show clients zzz", want: []string{"No clients match."}},
		{name: "devices", line: "show devices", want: []string{"STATE", "Online", "7.2.123 *", "3 devices"}},
		{name: "one device", line: "show device Core", want: []string{"Core Switch", "USW Lite 8 PoE", "7.3.83 available", "8 total, 4 up, 1 disabled, PoE 9.8 W", "Dream Machine Pro Max port 2"}},
		{name: "an access point lists radios", line: "show device AP Living Room", want: []string{"Radios", "5GHz", "80 MHz"}},
		{name: "interfaces of every device", line: "show interfaces", want: []string{"Core Switch", "PORT", "notconnect", "disabled", "auto 9.8 W"}},
		{name: "interfaces status has a titled table", line: "show interfaces status", want: []string{"Core Switch\n", "PORT"}},
		{name: "interfaces of a device without ports", line: "show interfaces AP Living Room", want: nil},
		{name: "one interface", line: "show interfaces Core 2", want: []string{"Core Switch port 2 (AP Living Room)", "connected", "1 GbE full-duplex", "auto 9.8 W"}},
		{name: "a disabled interface", line: "show interfaces Core Spare", want: []string{"shutdown", "disabled", "no link"}},
		{name: "poe", line: "show poe", want: []string{"OPER", "searching", "9.8 W delivered on 1 of 4 PoE ports"}},
		{name: "poe of a device", line: "show poe Core", want: []string{"Camera Driveway"}},
		{name: "networks", line: "show networks", want: []string{"VLAN", "Trusted", "192.168.10.0/24", "3 networks"}},
		{name: "vlans", line: "show vlans", want: []string{"IoT", "20"}},
		{name: "wifi", line: "show wifi", want: []string{"Nordlicht Guest", "WPA3_PERSONAL"}},
		{name: "port profiles", line: "show port-profiles", want: []string{"Trusted", "native"}},
		{name: "firewall policies", line: "show firewall policies", want: []string{"Block IoT to Internal", "BLOCK"}},
		{name: "firewall zones on an empty site", line: "show firewall zones", want: []string{"The site has no firewall zones."}},
		{name: "events", line: "show events", want: []string{"WHEN", "SEVERITY", "ago"}},
		{name: "topology", line: "show topology", want: []string{"Dream Machine Pro Max", "  Core Switch", "    AP Living Room", "WiFi 5GHz -52 dBm", "port 3"}},
		{name: "sites", line: "show sites", want: []string{"*  Default", "Lake House", "lake"}},
		{name: "version", line: "show version", want: []string{"UniFi Network", "10.0.160", "unifi-cli", "1.2.3", "home"}},
		{name: "running-config of one kind", line: "show running-config network", want: []string{`# running-config of site "Default": 3 objects`, "kind: Network", "vlanId: 20"}, lacks: []string{"WifiBroadcast"}},
		{name: "running-config of everything", line: "show running-config", want: []string{"kind: Network", "kind: WifiBroadcast", "kind: PortProfile", "---"}},
		{name: "history", line: "show history", want: []string{"    1  show history"}},
		{name: "help", line: "help", want: []string{"Modes", "When changes apply", "commit", "abort", "ctrl+r"}},
		{name: "show in device mode", setup: []string{"conf t", "device Core"}, line: "show", want: []string{"Core Switch", "Firmware"}},
		{name: "show in client mode", setup: []string{"conf t", "client nas"}, line: "show", want: []string{"nas", "Synology", "Core Switch #3"}},
		{name: "show in range mode", setup: []string{"conf t", "int range Core 1-2"}, line: "show", want: []string{"Uplink UDM", "AP Living Room"}, lacks: []string{"Office Desk"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, _ := newShell(t)
			run(t, engine, tc.setup...)

			result := engine.Execute(t.Context(), tc.line)
			if tc.want == nil {
				if result.Err == nil {
					t.Fatalf("line %q succeeded:\n%s", tc.line, result.Output)
				}

				return
			}

			if result.Err != nil {
				t.Fatalf("line %q failed: %v", tc.line, result.Err)
			}

			assertContains(t, result.Output, tc.want...)
			assertLacks(t, result.Output, tc.lacks...)

			if result.Changed {
				t.Errorf("a show command reported a change")
			}
		})
	}
}

func TestShowEventsCount(t *testing.T) {
	engine, backend := newShell(t)

	run(t, engine, "show events", "show events 3")

	queries := calls(backend, unifimocks.MethodEvents)
	if len(queries) != 2 || queries[0].EventQuery.Limit != 20 || queries[1].EventQuery.Limit != 3 {
		t.Errorf("event queries = %+v", queries)
	}

	for _, line := range []string{"show events many", "show events 0", "show events 100000"} {
		if result := engine.Execute(t.Context(), line); result.Err == nil {
			t.Errorf("%q was accepted", line)
		}
	}
}

func TestRendererAndWidth(t *testing.T) {
	engine, _ := newShell(t, shell.WithWidth(72))

	result := run(t, engine, "show version")
	if len(result.Blocks) != 1 {
		t.Fatalf("blocks = %d, want 1", len(result.Blocks))
	}

	if _, isPairs := result.Blocks[0].(shell.Pairs); !isPairs {
		t.Errorf("show version produced %T, want Pairs", result.Blocks[0])
	}

	if result.Data == nil {
		t.Errorf("show version carries no data")
	}
}
