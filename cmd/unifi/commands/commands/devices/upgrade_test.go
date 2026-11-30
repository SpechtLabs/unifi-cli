package devices_test

import (
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
)

func TestUpgrade(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		args         []string
		wantCode     int
		wants        []string
		wantUpgrades int
	}{
		{
			name:         "one device",
			args:         []string{"devices", "upgrade", "Office Switch", "--yes"},
			wants:        []string{"Updating Office Switch from 2.1.6 to 2.1.8.", "unifi devices get"},
			wantUpgrades: 1,
		},
		{
			name: "all shows what was updated, then that it was",
			args: []string{"devices", "upgrade", "--all", "--yes"},
			wants: []string{
				"DEVICE MODEL INSTALLED UPDATE RESULT Office Switch USW Flex 2.5G 8 PoE 2.1.6 → 2.1.8 started ✓ Started the firmware update of 1 device.",
			},
			wantUpgrades: 1,
		},
		{
			name:     "confirmation is required for a device that is online",
			args:     []string{"devices", "upgrade", "Office Switch"},
			wantCode: 1,
			wants:    []string{"This action needs confirmation"},
		},
		{
			name:     "all shows what it asks about before it asks",
			args:     []string{"devices", "upgrade", "--all"},
			wantCode: 1,
			wants:    []string{"DEVICE MODEL INSTALLED UPDATE Office Switch", "This action needs confirmation"},
		},
		{
			name:  "a device without an update is left alone, which is not an error",
			args:  []string{"devices", "upgrade", "Core Switch"},
			wants: []string{"Core Switch already runs its latest firmware (7.2.123)."},
		},
		{
			name:     "neither device nor --all",
			args:     []string{"devices", "upgrade"},
			wantCode: 1,
			wants:    []string{"No device was named.", "--all"},
		},
		{
			name:     "device and --all",
			args:     []string{"devices", "upgrade", "Office Switch", "--all"},
			wantCode: 1,
			wants:    []string{"`--all` and device names cannot be combined."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			expect(t, run(t, env, tc.args...), tc.wantCode, tc.wants...)

			upgrades := 0

			for _, action := range env.Controller.Actions() {
				if action.Command == "upgrade" {
					upgrades++
				}
			}

			if upgrades != tc.wantUpgrades {
				t.Errorf("the controller received %d upgrades, want %d: %+v", upgrades, tc.wantUpgrades, env.Controller.Actions())
			}
		})
	}
}

func TestUpgradeSeveralGoesLeafFirstAndReportsEveryDevice(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	// Named gateway first; the order of the run is by topology, not by the
	// order of the arguments: the Office Switch hangs on the Core Switch,
	// which hangs on the gateway.
	result := run(t, env, "devices", "upgrade", "Dream Machine Pro Max", "Core Switch", "Office Switch", "--yes")
	expect(t, result, 0, "DEVICE", "RESULT", "started", "up to date", "Started the firmware update of 1 device.")

	office := strings.Index(result.Stdout, "Office Switch")
	core := strings.Index(result.Stdout, "Core Switch")
	gateway := strings.Index(result.Stdout, "Dream Machine Pro Max")

	if office > core || core > gateway {
		t.Errorf("the devices are not reported leaf-first (office, core, gateway):\n%s", result.Stdout)
	}

	var results []support.ActionResult

	decode(t, run(t, clitest.New(t), "devices", "upgrade", "Dream Machine Pro Max", "Office Switch", "--yes", "-o", "json"), &results)

	if len(results) != 2 || results[0].Target.Name != "Office Switch" || results[0].Status != support.StatusOK ||
		results[1].Target.Name != "Dream Machine Pro Max" || results[1].Status != support.StatusUnchanged {
		t.Fatalf("results = %+v, want the switch started first and the gateway unchanged", results)
	}

	if len(results[0].Changes) != 1 || !strings.Contains(results[0].Changes[0], "from 2.1.6 to 2.1.8") {
		t.Errorf("the changes of the update do not name the versions: %+v", results[0].Changes)
	}
}

func TestUpgradeGoesOnPastAFailureAndExitsNonZero(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	env.Credentials.Seed("local", credential.Secret{APIKey: mockcontroller.DefaultReadOnlyAPIKey})

	result := run(t, env, "devices", "upgrade", "Office Switch", "Core Switch", "--yes")
	if result.Code != support.ExitError {
		t.Fatalf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", result.Code, support.ExitError, result.Stdout, result.Stderr)
	}

	flat := strings.Join(strings.Fields(result.Stdout), " ")

	// The device after the failed one is still dealt with and reported.
	for _, want := range []string{"Office Switch", "failed", "Core Switch", "up to date", "The firmware update failed for 1 device and was started for 0."} {
		if !strings.Contains(flat, want) {
			t.Errorf("the report lacks %q:\n%s", want, result.Stdout)
		}
	}

	var results []support.ActionResult

	structured := run(t, env, "devices", "upgrade", "Office Switch", "Core Switch", "--yes", "-o", "json")
	if structured.Code != support.ExitError {
		t.Errorf("the structured run exited %d, want %d", structured.Code, support.ExitError)
	}

	structured.Code = 0
	decode(t, structured, &results)

	if len(results) != 2 || results[0].Status != support.StatusFailed || results[1].Status != support.StatusUnchanged {
		t.Errorf("results = %+v, want a failed and an unchanged device", results)
	}

	// One named device that fails is an ordinary error.
	single := run(t, env, "devices", "upgrade", "Office Switch", "--yes")
	expect(t, single, 1, "The firmware of Office Switch could not be updated", "read-only keys cannot")
}

func TestUpgradeRefusesADeviceThatIsNotOnline(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	// Cut the Office Switch off, then ask for its update.
	expect(t, run(t, env, "ports", "disable", "Core Switch", "Office Switch", "--yes"), 0, "Disabled")
	expect(t, run(t, env, "devices", "upgrade", "Office Switch", "--yes"), 1,
		`The device "Office Switch" is not online, so its firmware cannot be updated.`)

	// --all only takes what can be updated right now.
	expect(t, run(t, env, "devices", "upgrade", "--all", "--yes"), 0, "Every device runs its latest firmware.")
}

func TestUpgradeAllStructured(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	var started []support.ActionResult

	decode(t, run(t, env, "devices", "upgrade", "--all", "--yes", "-o", "json"), &started)

	if len(started) != 1 || started[0].Target.Name != "Office Switch" || started[0].Action != "upgrade" || started[0].Status != support.StatusOK {
		t.Fatalf("started = %+v, want the Office Switch", started)
	}

	// The update is under way, so nothing is left to update.
	var again []support.ActionResult

	decode(t, run(t, env, "devices", "upgrade", "--all", "--yes", "-o", "json"), &again)

	if len(again) != 0 {
		t.Errorf("a second run started %+v, want nothing", again)
	}

	expect(t, run(t, env, "devices", "upgrade", "--all", "--yes"), 0, "Every device runs its latest firmware.")
}
