package devices_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/devices"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

func TestUpgrade(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		args         []string
		wantCode     int
		wants        []string
		wantStderr   []string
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
				"DEVICE MODEL INSTALLED UPDATE Office Switch USW Flex 2.5G 8 PoE 2.1.6 → 2.1.8 ✓ Started the firmware update of 1 device.",
			},
			wantUpgrades: 1,
		},
		{
			name:     "confirmation is required",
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
			name:     "device without an update",
			args:     []string{"devices", "upgrade", "Core Switch", "--yes"},
			wantCode: 1,
			wants:    []string{`The device "Core Switch" already runs its latest firmware (7.2.123).`, "unifi devices get --upgradable"},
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
			wants:    []string{"`--all` and a device name cannot be combined."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			result := run(t, env, tc.args...)
			expect(t, result, tc.wantCode, tc.wants...)

			if len(tc.wantStderr) > 0 {
				expect(t, clitest.Result{Stdout: result.Stderr}, 0, tc.wantStderr...)
			}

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

func TestUpgradeAllStructured(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	var started []devices.Upgrade

	decode(t, run(t, env, "devices", "upgrade", "--all", "--yes", "-o", "json"), &started)

	if len(started) != 1 || started[0].Device != "Office Switch" || started[0].From != "2.1.6" || started[0].To != "2.1.8" {
		t.Fatalf("started = %+v, want the Office Switch from 2.1.6 to 2.1.8", started)
	}

	// The update is under way, so nothing is left to update.
	var again []devices.Upgrade

	second := run(t, env, "devices", "upgrade", "--all", "--yes", "-o", "json")
	decode(t, second, &again)

	if len(again) != 0 {
		t.Errorf("a second run started %+v, want nothing", again)
	}

	expect(t, run(t, env, "devices", "upgrade", "--all", "--yes"), 0, "Every device runs its latest firmware.")
}
