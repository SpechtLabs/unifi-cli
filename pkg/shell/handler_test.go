package shell_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	unifimocks "github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/shell"
	"github.com/spechtlabs/unifi-cli/pkg/shell/mocks"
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

			// Commands that would cut something off ask first; when they
			// do, nothing may have been sent yet.
			if result.Confirm != "" {
				if sent := calls(backend, unifimocks.MethodSetPort); len(sent) != 0 {
					t.Fatalf("the port was changed before the confirmation")
				}

				result = engine.Execute(t.Context(), "y")
			}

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
			if result.Confirm != "" {
				result = run(t, engine, "y")
			}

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

	if hasStaged(engine) {
		t.Errorf("the edit is still dirty after commit")
	}

	again := run(t, engine, "commit")
	assertContains(t, again.Output, "Nothing to commit.")

	run(t, engine, "enable")

	if !hasStaged(engine) {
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

			if hasStaged(engine) {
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
	assertContains(t, entered.Output, `New network "Lab".`, "Only `commit` creates it")

	run(t, engine, "vlan 77", "abort")

	if creates := calls(backend, unifimocks.MethodCreateResource); len(creates) != 0 {
		t.Fatalf("an aborted object was created")
	}

	run(t, engine, "network Lab", "vlan 77", "set ipv4Configuration.subnet 10.77.0.0/24")

	created := run(t, engine, "commit")
	assertContains(t, created.Output, `network "Lab" (new)`, `+ name: "Lab"`, "+ vlanId: 77", `Network "Lab" created.`)

	run(t, engine, "exit")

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

// A mistyped name must never create an object, and nothing is applied
// without an explicit commit.
func TestLeavingNeverCreatesOrApplies(t *testing.T) {
	cases := []struct {
		name   string
		enter  []string
		leave  string
		notice string
	}{
		{name: "a new object, exit", enter: []string{"network Typo"}, leave: "exit", notice: `The new network "Typo" was not created. Use ` + "`commit`" + ` to create it.`},
		{name: "a new object with fields, end", enter: []string{"network Typo", "vlan 77"}, leave: "end", notice: `The new network "Typo" was not created.`},
		{name: "a new object, quit", enter: []string{"wifi Typo"}, leave: "quit", notice: `The new WiFi network "Typo" was not created.`},
		{name: "a new object, another mode", enter: []string{"network Typo"}, leave: "device Core", notice: "was not created"},
		{name: "one staged change, exit", enter: []string{"network IoT", "vlan 33"}, leave: "exit", notice: "Discarded 1 staged change of the network \"IoT\". Use `commit` to apply."},
		{name: "two staged changes, end", enter: []string{"network IoT", "vlan 33", "disable"}, leave: "end", notice: "Discarded 2 staged changes of the network"},
		{name: "staged changes, quit", enter: []string{"network IoT", "vlan 33"}, leave: "quit", notice: "Discarded 1 staged change"},
		{name: "staged changes, another mode", enter: []string{"network IoT", "vlan 33"}, leave: "network Trusted", notice: "Discarded 1 staged change"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, backend := newShell(t)
			run(t, engine, "conf t")
			run(t, engine, tc.enter...)

			if !hasStaged(engine) {
				t.Errorf("the prompt %q does not mark the uncommitted work", engine.Prompt().String())
			}

			left := run(t, engine, tc.leave)
			assertContains(t, left.Output, tc.notice)

			if left.Changed {
				t.Errorf("leaving reported a change on the controller")
			}

			for _, call := range backend.Controller.Calls() {
				if call.Method == unifimocks.MethodCreateResource || call.Method == unifimocks.MethodUpdateResource {
					t.Errorf("leaving the mode called %s", call.Method)
				}
			}

			if engine.Mode() == shell.ModeResource && tc.leave != "network Trusted" {
				t.Errorf("the shell is still in the resource mode")
			}
		})
	}
}

func TestAbortCountsItsChanges(t *testing.T) {
	engine, _ := newShell(t)
	run(t, engine, "conf t", "network IoT", "vlan 33")

	one := run(t, engine, "abort")
	assertContains(t, one.Output, "Discarded 1 staged change.")

	run(t, engine, "network IoT", "vlan 33", "disable")

	two := run(t, engine, "abort")
	assertContains(t, two.Output, "Discarded 2 staged changes.")

	run(t, engine, "network Typo")

	fresh := run(t, engine, "abort")
	assertContains(t, fresh.Output, `Discarded the new network "Typo".`)
}

// withPassphrase gives the WiFi network "Nordlicht" a passphrase.
func withPassphrase(backend *mocks.Backend, passphrase string) {
	for index, current := range backend.Controller.Resources[resource.KindWifiBroadcast] {
		if current.Metadata.Name == "Nordlicht" {
			current.Spec["securityConfiguration"] = map[string]any{"type": "WPA3_PERSONAL", "passphrase": passphrase}
			backend.Controller.Resources[resource.KindWifiBroadcast][index] = current
		}
	}
}

// Secrets live in the staged spec only: nothing that leaves the engine
// (rendered output, blocks, data, the JSON filter) may carry one.
func TestResourceModeNeverShowsSecrets(t *testing.T) {
	const stored, typed = "correct-horse-battery", "tr0ub4dor-and-3"

	engine, backend := newShell(t)
	withPassphrase(backend, stored)

	leaked := func(step string, result shell.Result) {
		t.Helper()

		encoded, _ := json.Marshal(result.Data)
		everything := result.Output + result.Problem + fmt.Sprintf("%+v", result.Blocks) + string(encoded)

		for _, secret := range []string{stored, typed} {
			if strings.Contains(everything, secret) {
				t.Errorf("%s leaks the passphrase %q:\n%s", step, secret, everything)
			}
		}
	}

	for _, line := range []string{
		"show wifi", "show wifi | json", "show running-config wifi",
		"conf t", "wifi Nordlicht", "show", "show | json",
		"set securityConfiguration.passphrase " + typed,
		"diff", "diff | json", "show", "show | json", "commit", "show", "end", "show history",
	} {
		result := engine.Execute(t.Context(), line)
		if result.Err != nil {
			t.Fatalf("line %q failed: %v", line, result.Err)
		}

		leaked(line, result)

		switch line {
		case "show":
			assertContains(t, result.Output, "passphrase: <redacted>")
		case "diff":
			assertContains(t, result.Output, "securityConfiguration.passphrase: <redacted>")
		case "set securityConfiguration.passphrase " + typed:
			assertContains(t, result.Output, "securityConfiguration.passphrase = <redacted>")
		}
	}

	// The controller still gets the real value.
	updates := calls(backend, unifimocks.MethodUpdateResource)
	if len(updates) != 1 {
		t.Fatalf("UpdateResource calls = %d, want 1", len(updates))
	}

	security, _ := updates[0].Manifest.Spec["securityConfiguration"].(map[string]any)
	if security["passphrase"] != typed {
		t.Errorf("the controller received the passphrase %v, want the typed one", security["passphrase"])
	}
}

func TestSecretsNeverReachTheHistory(t *testing.T) {
	const secret = "tr0ub4dor-and-3"

	cases := []struct {
		name string
		line string
		want string
	}{
		{name: "set", line: "set securityConfiguration.passphrase " + secret, want: "set securityConfiguration.passphrase <redacted>"},
		{name: "abbreviated", line: "se securityConfiguration.passphrase " + secret, want: "se securityConfiguration.passphrase <redacted>"},
		{name: "one letter and blanks", line: "  s   x_passphrase   " + secret + " ", want: "s   x_passphrase <redacted>"},
		{name: "quoted value with blanks", line: `set securityConfiguration.passphrase "` + secret + ` two words"`, want: "set securityConfiguration.passphrase <redacted>"},
		{name: "a password", line: "set radius.password " + secret, want: "set radius.password <redacted>"},
		{name: "not a secret", line: "set name Lab", want: "set name Lab"},
		{name: "a user name is not a secret", line: "set auth.username admin", want: "set auth.username admin"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "history")
			history := shell.NewHistory(shell.WithHistoryFile(path))

			engine, _ := newShell(t, shell.WithHistory(history))
			run(t, engine, "conf t", "wifi Nordlicht")

			// Whether the line is valid or not, the secret is not kept.
			engine.Execute(t.Context(), tc.line)

			entries := history.Entries()
			if last := entries[len(entries)-1]; last != tc.want {
				t.Errorf("the history keeps %q, want %q", last, tc.want)
			}

			if saveErr := history.Save(); saveErr != nil {
				t.Fatalf("save: %v", saveErr)
			}

			stored, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatalf("read: %v", readErr)
			}

			shown := run(t, engine, "abort", "end", "show history")

			if tc.want != tc.line && (strings.Contains(string(stored), secret) || strings.Contains(shown.Output, secret)) {
				t.Errorf("the secret reached the history file or `show history`:\n%s\n%s", stored, shown.Output)
			}
		})
	}
}

func TestEnteringAnObjectReadsOnlyThatObject(t *testing.T) {
	engine, backend := newShell(t)
	run(t, engine, "conf t")
	backend.Controller.ResetCalls()

	run(t, engine, "network IoT")

	if full := calls(backend, unifimocks.MethodListResources); len(full) != 0 {
		t.Errorf("entering a mode listed every object in full %d times", len(full))
	}

	if gets := calls(backend, unifimocks.MethodGetResource); len(gets) != 1 || gets[0].ID != "0e7a0000-0000-4000-8000-000000000020" {
		t.Errorf("GetResource calls = %+v, want one for the network", gets)
	}

	if summaries := calls(backend, unifimocks.MethodListSummaries); len(summaries) != 1 {
		t.Errorf("summary lists = %d, want 1", len(summaries))
	}
}

func TestClear(t *testing.T) {
	engine, _ := newShell(t)

	result := run(t, engine, "clear")
	if !result.Clear || result.Output != "" {
		t.Errorf("clear: Clear=%v output=%q", result.Clear, result.Output)
	}

	if run(t, engine, "show version").Clear {
		t.Errorf("another command asks to clear the screen")
	}
}

func TestModeBannersSayWhenChangesApply(t *testing.T) {
	engine, _ := newShell(t)
	run(t, engine, "conf t")

	port := run(t, engine, "interface Core NAS")
	assertContains(t, port.Output, "change the port immediately", "nothing to commit")

	if hasStaged(engine) {
		t.Errorf("the interface prompt carries the staged mark")
	}

	run(t, engine, "poe auto")

	if hasStaged(engine) {
		t.Errorf("the interface prompt carries the staged mark after a change")
	}

	object := run(t, engine, "network IoT")
	assertContains(t, object.Output, "staged", "only `commit` applies them")
}

// The shell asks exactly when the command line does: only when the action
// would cut off something that is up right now.
func TestConfirmationsFollowTheCommandLine(t *testing.T) {
	cases := []struct {
		name  string
		setup []string
		line  string
		asks  string
	}{
		{name: "shutdown of a port with link", setup: []string{"conf t", "int Core NAS"}, line: "shutdown", asks: "Shut down Core Switch port 3 (NAS)?"},
		{name: "shutdown of a port that delivers power", setup: []string{"conf t", "int Core 2"}, line: "shutdown", asks: "Shut down"},
		{name: "shutdown of a port without link", setup: []string{"conf t", "int Core 6"}, line: "shutdown"},
		{name: "shutdown of a disabled port", setup: []string{"conf t", "int Core Spare"}, line: "shutdown"},
		{name: "shutdown of a range without link", setup: []string{"conf t", "int range Core 6-7"}, line: "shutdown"},
		{name: "shutdown of a range with one live port", setup: []string{"conf t", "int range Core 4-6"}, line: "shutdown", asks: "Shut down Core Switch ports 4-6?"},
		{name: "poe off on a port that delivers power", setup: []string{"conf t", "int Core 2"}, line: "poe off", asks: "Turn PoE off on Core Switch port 2"},
		{name: "no poe on a port that delivers power", setup: []string{"conf t", "int Core 2"}, line: "no poe", asks: "Turn PoE off"},
		{name: "poe off on a port that delivers none", setup: []string{"conf t", "int Core 5"}, line: "poe off"},
		{name: "poe auto never asks", setup: []string{"conf t", "int Core 2"}, line: "poe auto"},
		{name: "no shutdown never asks", setup: []string{"conf t", "int Core NAS"}, line: "no shutdown"},
		{name: "reload of an online device", line: "reload Core", asks: "Proceed with reload"},
		{name: "upgrade of an online device", line: "upgrade Core", asks: "Upgrade"},
		{name: "block of a connected client", line: "block nas", asks: `Block "nas" from the network?`},
		{name: "block of a client that is not connected", line: "block Unknown Tablet"},
		{name: "unblock never asks", line: "unblock Unknown Tablet"},
		{name: "kick never asks", line: "kick nas"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, backend := newShell(t)
			run(t, engine, tc.setup...)
			backend.Controller.ResetCalls()

			result := run(t, engine, tc.line)
			sent := len(backend.Controller.Calls()) - len(calls(backend, unifimocks.MethodDevices)) - len(calls(backend, unifimocks.MethodClients))

			if tc.asks == "" {
				if result.Confirm != "" || engine.Pending() {
					t.Fatalf("%q asked %q although nothing is cut off", tc.line, result.Confirm)
				}

				if !result.Changed {
					t.Errorf("%q did not run at once", tc.line)
				}

				return
			}

			assertContains(t, result.Confirm, tc.asks)

			if sent != 0 || result.Changed {
				t.Errorf("%q acted before the confirmation", tc.line)
			}
		})
	}
}

// Devices that are not online have nothing to disrupt.
func TestOfflineDevicesAreNotAskedAbout(t *testing.T) {
	engine, backend := newShell(t)

	for index := range backend.Controller.DevicesResult {
		backend.Controller.DevicesResult[index].State = api.DeviceOffline
	}

	for _, line := range []string{"reload Core", "upgrade Core"} {
		result := run(t, engine, line)
		if result.Confirm != "" || !result.Changed {
			t.Errorf("%q on an offline device: confirm=%q changed=%v", line, result.Confirm, result.Changed)
		}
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
		{name: "clients", line: "show clients", want: []string{"NAME", "CONNECTION", "nas", "wired", "WiFi 5 GHz", "blocked", "Core Switch #3"}},
		{name: "clients filtered to nothing", line: `show clients name == "zzz"`, want: []string{"No clients match."}},
		{name: "devices", line: "show devices", want: []string{"STATE", "Online", "7.2.123 *"}},
		{name: "one device", line: "show device Core", want: []string{"Core Switch", "USW Lite 8 PoE", "7.3.83 available", "8 total, 4 up, 1 disabled, PoE 9.8 W", "Dream Machine Pro Max port 2"}},
		{name: "an access point lists radios", line: "show device AP Living Room", want: []string{"Radios", "5GHz", "80 MHz"}},
		{name: "interfaces of every device", line: "show interfaces", want: []string{"Core Switch", "PORT", "notconnect", "disabled", "auto 9.8 W"}},
		{name: "interfaces status has a titled table", line: "show interfaces status", want: []string{"Core Switch\n", "PORT"}},
		{name: "interfaces of a device without ports", line: "show interfaces AP Living Room", want: nil},
		{name: "one interface", line: "show interfaces Core 2", want: []string{"Core Switch port 2 (AP Living Room)", "connected", "1 GbE full-duplex", "auto 9.8 W"}},
		{name: "a disabled interface", line: "show interfaces Core Spare", want: []string{"shutdown", "disabled", "no link"}},
		{name: "poe", line: "show poe", want: []string{"OPER", "searching", "9.8 W delivered on 1 of 4 PoE ports"}},
		{name: "poe of a device", line: "show poe Core", want: []string{"Camera Driveway"}},
		{name: "networks", line: "show networks", want: []string{"VLAN", "Trusted", "192.168.10.0/24"}},
		{name: "vlans", line: "show vlans", want: []string{"IoT", "20"}},
		{name: "wifi", line: "show wifi", want: []string{"Nordlicht Guest", "WPA3 Personal"}},
		{name: "port profiles", line: "show port-profiles", want: []string{"Trusted", "Native"}},
		{name: "firewall policies", line: "show firewall policies", want: []string{"Block IoT to Internal", "Block"}},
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

// The list endpoint may leave out fields a table shows. The shell then
// reads the objects in full, like `unifi <kind> get`, instead of printing
// placeholders.
func TestShowKindReadsFullObjectsWhenSummariesLackColumns(t *testing.T) {
	engine, backend := newShell(t)

	backend.Controller.ListResourceSummariesFunc = func(_ context.Context, _ api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
		stored := backend.Controller.Resources[descriptor.Kind]
		summaries := make([]api.Manifest, 0, len(stored))

		for _, full := range stored {
			summary := full
			summary.Spec = map[string]any{}

			for key, value := range full.Spec {
				if _, nested := value.(map[string]any); !nested {
					summary.Spec[key] = value
				}
			}

			summaries = append(summaries, summary)
		}

		return summaries, nil
	}

	networks := run(t, engine, "show networks")
	assertContains(t, networks.Output, "192.168.10.0/24", "192.168.20.0/24")

	if full := calls(backend, unifimocks.MethodListResources); len(full) != 1 || full[0].Kind != resource.KindNetwork {
		t.Errorf("full lists = %+v, want one for the networks", full)
	}

	// A kind whose summaries hold every column costs no second request.
	backend.Controller.ResetCalls()
	run(t, engine, "show port-profiles")

	if full := calls(backend, unifimocks.MethodListResources); len(full) != 0 {
		t.Errorf("port profiles were read in full although their summaries suffice")
	}
}

// A passphrase that exists and is replaced is a change, not an addition,
// and both sides stay redacted.
func TestDiffOfAnExistingSecret(t *testing.T) {
	engine, backend := newShell(t)
	withPassphrase(backend, "correct-horse-battery")

	run(t, engine, "conf t", "wifi Nordlicht", "set securityConfiguration.passphrase tr0ub4dor-and-3")

	diff := run(t, engine, "diff")
	assertContains(t, diff.Output, "~ securityConfiguration.passphrase: <redacted> -> <redacted> (changed)")
	assertLacks(t, diff.Output, "+ securityConfiguration.passphrase", "correct-horse", "tr0ub4dor")

	// A secret that did not exist before is an addition.
	run(t, engine, "abort", "wifi Nordlicht Guest", "set securityConfiguration.passphrase tr0ub4dor-and-3")

	added := run(t, engine, "diff")
	assertContains(t, added.Output, "+ securityConfiguration.passphrase: <redacted>")
	assertLacks(t, added.Output, "(changed)")
}
