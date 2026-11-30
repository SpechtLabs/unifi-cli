package devices_test

import (
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
)

// MAC addresses of the fixture's devices.
const (
	coreMAC    = "02:15:6d:00:01:02"
	officeMAC  = "02:15:6d:00:01:03"
	gardenMAC  = "02:15:6d:00:01:14"
	pendingMAC = "02:15:6d:00:01:20"
)

func TestActions(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		args        []string
		stdin       string
		wantCode    int
		wants       []string
		wantCommand string
		wantMAC     string
	}{
		{
			name:        "restart with --yes",
			args:        []string{"devices", "restart", "Core Switch", "--yes"},
			wants:       []string{"Restarting Core Switch.", "unifi devices get"},
			wantCommand: "restart", wantMAC: coreMAC,
		},
		{
			name:     "restart without confirmation is refused",
			args:     []string{"devices", "restart", "Core Switch"},
			wantCode: 1,
			wants:    []string{"This action needs confirmation", "--yes"},
		},
		{
			name:        "adopt a pending device by name",
			args:        []string{"devices", "adopt", "flex mini"},
			wants:       []string{"Adopting USW Flex Mini."},
			wantCommand: "adopt", wantMAC: pendingMAC,
		},
		{
			name:        "adopt a pending device by mac",
			args:        []string{"devices", "adopt", "02-15-6D-00-01-20"},
			wants:       []string{"Adopting USW Flex Mini."},
			wantCommand: "adopt", wantMAC: pendingMAC,
		},
		{
			name:  "adopting an adopted device changes nothing and says so",
			args:  []string{"devices", "adopt", "Core Switch"},
			wants: []string{"Core Switch is already adopted."},
		},
		{
			name:     "restart an offline device",
			args:     []string{"devices", "restart", "AP Garden", "--yes"},
			wantCode: 1,
			wants:    []string{`The device "AP Garden" is offline, so it cannot be restarted.`, "Check its power and its uplink", "unifi ports cycle"},
		},
		{
			name:     "restart a device that is not adopted",
			args:     []string{"devices", "restart", "USW Flex Mini", "--yes"},
			wantCode: 1,
			wants:    []string{`The device "USW Flex Mini" is not adopted yet`, "unifi devices adopt"},
		},
		{
			name:     "an unknown name among several stops the command before anything is done",
			args:     []string{"devices", "restart", "AP Office", "toaster", "--yes"},
			wantCode: 1,
			wants:    []string{`No device matches "toaster".`},
		},
		{
			name:     "an ambiguous name among several stops the command before anything is done",
			args:     []string{"devices", "restart", "AP Office", "switch", "--yes"},
			wantCode: 1,
			wants:    []string{`"switch" matches 3 devices.`},
		},
		{
			name:     "locate an offline device",
			args:     []string{"devices", "locate", "AP Garden"},
			wantCode: 1,
			wants:    []string{`The device "AP Garden" is offline, so it cannot be located.`},
		},
		{
			name:        "adopt accepts --yes although it never asks",
			args:        []string{"devices", "adopt", "flex mini", "--yes"},
			wants:       []string{"Adopting USW Flex Mini."},
			wantCommand: "adopt", wantMAC: pendingMAC,
		},
		{
			name:        "locate accepts --yes although it never asks",
			args:        []string{"devices", "locate", "Office Switch", "-y"},
			wants:       []string{"The LED of Office Switch is blinking."},
			wantCommand: "set-locate", wantMAC: officeMAC,
		},
		{
			name:        "forget with -y",
			args:        []string{"devices", "forget", "AP Garden", "-y"},
			wants:       []string{"Forgot AP Garden."},
			wantCommand: "delete-device", wantMAC: gardenMAC,
		},
		{
			name:     "forget without confirmation is refused",
			args:     []string{"devices", "forget", "AP Garden"},
			wantCode: 1,
			wants:    []string{"This action needs confirmation"},
		},
		{
			name:        "locate",
			args:        []string{"devices", "locate", "Office Switch"},
			wants:       []string{"The LED of Office Switch is blinking.", `unifi devices locate "Office Switch" --off`},
			wantCommand: "set-locate", wantMAC: officeMAC,
		},
		{
			name:        "locate off",
			args:        []string{"devices", "locate", "Office Switch", "--off"},
			wants:       []string{"The LED of Office Switch stopped blinking."},
			wantCommand: "unset-locate", wantMAC: officeMAC,
		},
		{
			name:     "unknown device",
			args:     []string{"devices", "restart", "toaster", "--yes"},
			wantCode: 1,
			wants:    []string{`No device matches "toaster".`},
		},
		{
			name:     "missing argument",
			args:     []string{"devices", "restart"},
			wantCode: 1,
			wants:    []string{"`unifi devices restart` needs at least one device."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			env.Stdin = tc.stdin

			expect(t, run(t, env, tc.args...), tc.wantCode, tc.wants...)

			actions := env.Controller.Actions()

			if tc.wantCommand == "" {
				if len(actions) != 0 {
					t.Errorf("the controller received %+v, want no action", actions)
				}

				return
			}

			if len(actions) != 1 || actions[0].Command != tc.wantCommand || actions[0].MAC != tc.wantMAC {
				t.Errorf("the controller received %+v, want one %q for %s", actions, tc.wantCommand, tc.wantMAC)
			}
		})
	}
}

func TestActionStructuredResult(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	// A verb that takes several devices always answers with a list.
	var restarted []support.ActionResult

	decode(t, run(t, env, "devices", "restart", "AP Office", "--yes", "-o", "json"), &restarted)

	if len(restarted) != 1 {
		t.Fatalf("restarted = %+v, want one result", restarted)
	}

	result := restarted[0]
	if result.Status != support.StatusOK || result.Action != "restart" || result.Message != "Restarting AP Office." ||
		result.Target.Kind != support.TargetDevice || result.Target.Name != "AP Office" || result.Target.MAC == "" ||
		len(result.Changes) != 1 {
		t.Errorf("result = %+v", result)
	}

	// A verb with one target answers with one object.
	var adopted support.ActionResult

	decode(t, run(t, env, "devices", "adopt", "Core Switch", "-o", "json"), &adopted)

	if adopted.Status != support.StatusUnchanged || adopted.Action != "adopt" || adopted.Changes == nil || len(adopted.Changes) != 0 {
		t.Errorf("adopting an adopted device = %+v, want an unchanged result with an empty list of changes", adopted)
	}
}

func TestActionsOnSeveralDevices(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	result := run(t, env, "devices", "restart", "AP Office", "AP Living Room", "ap office", "--yes")
	expect(t, result, 0, "Restarting AP Office.", "Restarting AP Living Room.")

	restarts := []string{}

	for _, action := range env.Controller.Actions() {
		if action.Command == "restart" {
			restarts = append(restarts, action.MAC)
		}
	}

	// A device named twice is restarted once.
	if len(restarts) != 2 {
		t.Errorf("the controller received restarts for %v, want two devices", restarts)
	}

	var located []support.ActionResult

	decode(t, run(t, env, "devices", "locate", "Core Switch", "Office Switch", "-o", "json"), &located)

	if len(located) != 2 || located[0].Target.Name != "Core Switch" || located[1].Target.Name != "Office Switch" {
		t.Errorf("located = %+v", located)
	}
}

func TestOneConfirmationPolicy(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		args     []string
		wantCode int
		wants    []string
	}{
		{name: "restarting an online device asks", args: []string{"devices", "restart", "AP Office"}, wantCode: 1, wants: []string{"This action needs confirmation"}},
		{name: "forgetting an offline device still asks, it is destroyed", args: []string{"devices", "forget", "AP Garden"}, wantCode: 1, wants: []string{"This action needs confirmation"}},
		{name: "locating never asks", args: []string{"devices", "locate", "AP Office"}, wants: []string{"is blinking"}},
		{name: "adopting never asks", args: []string{"devices", "adopt", "flex mini"}, wants: []string{"Adopting"}},
		{name: "a no-op never asks", args: []string{"devices", "upgrade", "Core Switch"}, wants: []string{"already runs its latest firmware"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			expect(t, run(t, clitest.New(t), tc.args...), tc.wantCode, tc.wants...)
		})
	}
}

func TestActionReportsARefusedChange(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	env.Credentials.Seed("local", credential.Secret{APIKey: mockcontroller.DefaultReadOnlyAPIKey})

	expect(t, run(t, env, "devices", "restart", "Core Switch", "--yes"), 1,
		`The device "Core Switch" could not be restarted.`, "read-only keys cannot")

	if actions := env.Controller.Actions(); len(actions) != 0 {
		t.Errorf("the controller acted on a read-only key: %+v", actions)
	}
}

func TestSeveralDevicesGoOnPastOneThatCannotBeActedOn(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	result := run(t, env, "devices", "restart", "AP Office", "AP Garden", "AP Living Room", "--yes")
	if result.Code != support.ExitError {
		t.Fatalf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", result.Code, support.ExitError, result.Stdout, result.Stderr)
	}

	flat := strings.Join(strings.Fields(result.Stdout), " ")
	for _, want := range []string{
		"✓ Restarting AP Office.", `✗ The device "AP Garden" is offline, so it cannot be restarted.`, "✓ Restarting AP Living Room.",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("the report lacks %q:\n%s", want, result.Stdout)
		}
	}

	restarted := 0

	for _, action := range env.Controller.Actions() {
		if action.Command == "restart" {
			restarted++
		}
	}

	if restarted != 2 {
		t.Errorf("the controller restarted %d devices, want the two that are online", restarted)
	}

	// Machines get every result too, not just the error.
	structured := run(t, clitest.New(t), "devices", "restart", "AP Office", "AP Garden", "--yes", "-o", "json")
	if structured.Code != support.ExitError {
		t.Errorf("the structured run exited %d, want %d", structured.Code, support.ExitError)
	}

	var results []support.ActionResult

	structured.Code = 0
	decode(t, structured, &results)

	if len(results) != 2 || results[0].Status != support.StatusOK || results[1].Status != support.StatusFailed ||
		results[1].Target.Name != "AP Garden" || !strings.Contains(results[1].Message, "is offline") {
		t.Errorf("results = %+v, want AP Office restarted and AP Garden failed with the reason", results)
	}

	// One device that cannot be acted on is still an ordinary error with
	// advice.
	expect(t, run(t, clitest.New(t), "devices", "restart", "AP Garden", "--yes"), 1,
		`The device "AP Garden" is offline, so it cannot be restarted.`, "Check its power and its uplink")
}

func TestNoFollowUpHintWhenNothingWasDone(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	unchanged := run(t, env, "devices", "adopt", "Core Switch")
	expect(t, unchanged, 0, "Core Switch is already adopted.")

	if strings.Contains(unchanged.Stdout, "Adoption takes") || strings.Contains(unchanged.Stdout, "→") {
		t.Errorf("a no-op carries a follow-up hint:\n%s", unchanged.Stdout)
	}

	upToDate := run(t, env, "devices", "upgrade", "Core Switch")
	expect(t, upToDate, 0, "already runs its latest firmware")

	if strings.Contains(upToDate.Stdout, "Follow the progress") {
		t.Errorf("a no-op carries a follow-up hint:\n%s", upToDate.Stdout)
	}

	// What was done still gets its hint, once, also next to a no-op.
	mixed := run(t, env, "devices", "restart", "AP Office", "--yes")
	expect(t, mixed, 0, "Restarting AP Office.", "Watch it come back")

	adopted := run(t, env, "devices", "adopt", "flex mini")
	expect(t, adopted, 0, "Adopting USW Flex Mini.", "Adoption takes a minute or two")
}

func TestUpgradeGoesOnPastADeviceThatIsNotOnline(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	// Cut the one device that has an update off the network.
	expect(t, run(t, env, "ports", "disable", "Core Switch", "Office Switch", "--yes"), 0, "Disabled")

	result := run(t, env, "devices", "upgrade", "Office Switch", "Core Switch", "--yes")
	if result.Code != support.ExitError {
		t.Fatalf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", result.Code, support.ExitError, result.Stdout, result.Stderr)
	}

	flat := strings.Join(strings.Fields(result.Stdout), " ")
	for _, want := range []string{"Office Switch", "failed", "not online", "Core Switch", "up to date", "failed for 1 device and was started for 0"} {
		if !strings.Contains(flat, want) {
			t.Errorf("the report lacks %q:\n%s", want, result.Stdout)
		}
	}
}
