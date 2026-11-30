package ports_test

import (
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

// coreMAC is the MAC address of the fixture's Core Switch.
const coreMAC = "02:15:6d:00:01:02"

func TestPoE(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		args      []string
		wantCode  int
		wants     []string
		wantModes map[string]api.PoEMode
	}{
		{
			name:      "off on a port that powers nothing needs no confirmation",
			args:      []string{"ports", "poe", "Core Switch", "8", "off"},
			wants:     []string{"Turned PoE off on port 8 of Core Switch."},
			wantModes: map[string]api.PoEMode{"8": api.PoEOff},
		},
		{
			name:      "off on a powering port asks first",
			args:      []string{"ports", "poe", "Core Switch", "Camera Driveway", "off"},
			wantCode:  1,
			wants:     []string{"This action needs confirmation"},
			wantModes: map[string]api.PoEMode{"10": api.PoEAuto},
		},
		{
			name:      "off on a powering port with --yes",
			args:      []string{"ports", "poe", "Core Switch", "Camera Driveway", "off", "--yes"},
			wants:     []string{`Turned PoE off on port 10 "Camera Driveway" of Core Switch.`},
			wantModes: map[string]api.PoEMode{"10": api.PoEOff},
		},
		{
			name:      "list of ports",
			args:      []string{"ports", "poe", "Core Switch", "5,6,7", "off"},
			wants:     []string{"Turned PoE off on ports 5-7 of Core Switch."},
			wantModes: map[string]api.PoEMode{"5": api.PoEOff, "6": api.PoEOff, "7": api.PoEOff, "8": api.PoEAuto},
		},
		{
			name:      "range mixed with a name",
			args:      []string{"ports", "poe", "Core Switch", "9-11,Intercom", "off", "-y"},
			wants:     []string{"Turned PoE off on ports 9-12 of Core Switch."},
			wantModes: map[string]api.PoEMode{"9": api.PoEOff, "10": api.PoEOff, "11": api.PoEOff, "12": api.PoEOff, "13": api.PoEAuto},
		},
		{
			name:      "on where PoE is on already changes nothing and says so",
			args:      []string{"ports", "poe", "Core Switch", "14,16", "on"},
			wants:     []string{"PoE already is on (auto) on ports 14, 16 of Core Switch."},
			wantModes: map[string]api.PoEMode{"14": api.PoEAuto},
		},
		{
			name:      "every verb accepts --yes although this one never asks",
			args:      []string{"ports", "poe", "Core Switch", "14", "auto", "--yes"},
			wants:     []string{"PoE already is on (auto) on port 14 of Core Switch."},
			wantModes: map[string]api.PoEMode{"14": api.PoEAuto},
		},
		{
			name:     "port without poe",
			args:     []string{"ports", "poe", "Core Switch", "NAS", "on"},
			wantCode: 1,
			wants:    []string{`Port 26 "NAS" of "Core Switch" does not supply PoE.`, `The PoE ports of "Core Switch" are 1-24.`},
		},
		{
			name:      "one incapable port stops the whole command",
			args:      []string{"ports", "poe", "Core Switch", "24-26", "off", "-y"},
			wantCode:  1,
			wants:     []string{`Port 25 "Uplink UDM", port 26 "NAS" of "Core Switch" do not supply PoE.`},
			wantModes: map[string]api.PoEMode{"24": api.PoEAuto},
		},
		{
			name:     "device without any poe",
			args:     []string{"ports", "poe", "Dream Machine Pro Max", "1", "on"},
			wantCode: 1,
			wants:    []string{`"Dream Machine Pro Max" has no PoE ports at all`},
		},
		{
			name:     "unknown action",
			args:     []string{"ports", "poe", "Core Switch", "5", "toggle"},
			wantCode: 1,
			wants:    []string{`"toggle" is not a PoE action.`, "`on` (or `auto`), `off` or `cycle`"},
		},
		{
			name:     "backwards range",
			args:     []string{"ports", "poe", "Core Switch", "8-5", "off"},
			wantCode: 1,
			wants:    []string{`The port range "8-5" runs backwards.`, "`5-8`"},
		},
		{
			name:     "range beyond the device",
			args:     []string{"ports", "poe", "Core Switch", "20-30", "off"},
			wantCode: 1,
			wants:    []string{"does not have all ports of the range 20-30"},
		},
		{
			name:     "missing action",
			args:     []string{"ports", "poe", "Core Switch", "5"},
			wantCode: 1,
			wants:    []string{"`unifi ports poe` takes three arguments: <device> <ports> <on|off|auto|cycle>."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			expect(t, run(t, env, tc.args...), tc.wantCode, tc.wants...)

			for reference, want := range tc.wantModes {
				if after := port(t, env, tc.args[2], reference); after.PoEMode != want {
					t.Errorf("port %s has PoE mode %q, want %q", reference, after.PoEMode, want)
				}
			}
		})
	}
}

func TestCycle(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		args      []string
		wantCode  int
		wants     []string
		wantPorts []int
	}{
		{
			name:      "poe cycle",
			args:      []string{"ports", "poe", "Core Switch", "AP Living Room", "cycle", "--yes"},
			wants:     []string{`Power-cycled port 17 "AP Living Room" of Core Switch.`, "needs a minute to boot"},
			wantPorts: []int{17},
		},
		{
			name:      "cycle verb with a range",
			args:      []string{"ports", "cycle", "Core Switch", "9-11", "-y"},
			wants:     []string{"Power-cycled ports 9-11 of Core Switch."},
			wantPorts: []int{9, 10, 11},
		},
		{
			name:     "confirmation is required",
			args:     []string{"ports", "cycle", "Core Switch", "17"},
			wantCode: 1,
			wants:    []string{"This action needs confirmation"},
		},
		{
			name:     "port without poe",
			args:     []string{"ports", "cycle", "Core Switch", "NAS", "-y"},
			wantCode: 1,
			wants:    []string{`Port 26 "NAS" of "Core Switch" does not supply PoE.`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			expect(t, run(t, env, tc.args...), tc.wantCode, tc.wants...)

			cycled := []int{}

			for _, action := range env.Controller.Actions() {
				if action.Command == "power-cycle" && action.MAC == coreMAC {
					cycled = append(cycled, action.PortIdx)
				}
			}

			if len(cycled) != len(tc.wantPorts) {
				t.Fatalf("the controller power-cycled ports %v, want %v", cycled, tc.wantPorts)
			}

			for index, want := range tc.wantPorts {
				if cycled[index] != want {
					t.Errorf("the controller power-cycled ports %v, want %v", cycled, tc.wantPorts)
				}
			}
		})
	}
}

func TestCycleRefusesAPortWithPoEOff(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	expect(t, run(t, env, "ports", "poe", "Core Switch", "9", "off", "--yes"), 0, "Turned PoE off")
	expect(t, run(t, env, "ports", "cycle", "Core Switch", "9", "--yes"), 1,
		`PoE is off on port 9 "Camera Front Door" of "Core Switch", so there is nothing to power-cycle.`,
		"`unifi ports poe \"Core Switch\" 9 on`")
}

func TestPoEOnlyTouchesWhatHasToChange(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	expect(t, run(t, env, "ports", "poe", "Core Switch", "8", "off"), 0, "Turned PoE off on port 8 of Core Switch.")

	// Ports 7 and 8: only 7 still has to change, and only 7 is reported.
	expect(t, run(t, env, "ports", "poe", "Core Switch", "7-8", "off"), 0, `Turned PoE off on port 7 "Apple TV" of Core Switch.`)
	expect(t, run(t, env, "ports", "poe", "Core Switch", "7-8", "off"), 0, "PoE already is off on ports 7-8 of Core Switch.")
	expect(t, run(t, env, "ports", "poe", "Core Switch", "7-8", "on"), 0, "Turned PoE on (auto) on ports 7-8 of Core Switch.")
}

func TestCycleOfAPortThatPowersNothingDoesNotAsk(t *testing.T) {
	t.Parallel()

	expect(t, run(t, clitest.New(t), "ports", "cycle", "Core Switch", "8"), 0, "Power-cycled port 8 of Core Switch.")
}
