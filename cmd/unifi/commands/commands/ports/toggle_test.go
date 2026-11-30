package ports_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

func TestToggle(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		args        []string
		wantCode    int
		wants       []string
		wantEnabled map[string]bool
	}{
		{
			name:        "disable with --yes",
			args:        []string{"ports", "disable", "Core Switch", "Printer", "--yes"},
			wants:       []string{`Disabled port 4 "Printer" of Core Switch.`},
			wantEnabled: map[string]bool{"4": false},
		},
		{
			name:        "disable asks first",
			args:        []string{"ports", "disable", "Core Switch", "Printer"},
			wantCode:    1,
			wants:       []string{"This action needs confirmation", "--yes"},
			wantEnabled: map[string]bool{"4": true},
		},
		{
			name:        "disable a range",
			args:        []string{"ports", "disable", "Core Switch", "20-22,24", "-y"},
			wants:       []string{"Disabled ports 20-22, 24 of Core Switch."},
			wantEnabled: map[string]bool{"20": false, "21": false, "22": false, "23": false, "24": false, "19": true},
		},
		{
			name:        "the uplink is refused",
			args:        []string{"ports", "disable", "Core Switch", "25", "--yes"},
			wantCode:    1,
			wants:       []string{`Port 25 "Uplink UDM" is the uplink of "Core Switch"`, "someone has to do that on site", "`--force`"},
			wantEnabled: map[string]bool{"25": true},
		},
		{
			name:        "the uplink inside a range is refused, and nothing is changed",
			args:        []string{"ports", "disable", "Core Switch", "24-26", "--yes"},
			wantCode:    1,
			wants:       []string{"is the uplink of"},
			wantEnabled: map[string]bool{"24": true, "25": true, "26": true},
		},
		{
			name:        "the uplink by name is refused",
			args:        []string{"ports", "disable", "Garage Switch", "Uplink Core", "--yes"},
			wantCode:    1,
			wants:       []string{`Port 8 "Uplink Core" is the uplink of "Garage Switch"`},
			wantEnabled: map[string]bool{"8": true},
		},
		{
			name:        "the uplink with --force",
			args:        []string{"ports", "disable", "Garage Switch", "8", "--yes", "--force"},
			wants:       []string{`Disabled port 8 "Uplink Core" of Garage Switch.`},
			wantEnabled: map[string]bool{"8": false},
		},
		{
			name:        "force still asks",
			args:        []string{"ports", "disable", "Garage Switch", "8", "--force"},
			wantCode:    1,
			wants:       []string{"This action needs confirmation"},
			wantEnabled: map[string]bool{"8": true},
		},
		{
			name:        "enable needs no confirmation",
			args:        []string{"ports", "enable", "Core Switch", "Spare"},
			wants:       []string{`Enabled port 23 "Spare" of Core Switch.`},
			wantEnabled: map[string]bool{"23": true},
		},
		{
			name:        "enable by number on another switch",
			args:        []string{"ports", "enable", "Garage Switch", "7"},
			wants:       []string{`Enabled port 7 "Old Printer" of Garage Switch.`},
			wantEnabled: map[string]bool{"7": true},
		},
		{
			name:        "disabling a port without link needs no confirmation",
			args:        []string{"ports", "disable", "Core Switch", "14-16"},
			wants:       []string{"Disabled ports 14-16 of Core Switch."},
			wantEnabled: map[string]bool{"14": false, "16": false},
		},
		{
			name:        "disabling a disabled port changes nothing and says so",
			args:        []string{"ports", "disable", "Core Switch", "Spare"},
			wants:       []string{`Port 23 "Spare" of Core Switch already is disabled.`},
			wantEnabled: map[string]bool{"23": false},
		},
		{
			name:        "enabling enabled ports changes nothing and says so",
			args:        []string{"ports", "enable", "Core Switch", "1-3", "--yes"},
			wants:       []string{"Ports 1-3 of Core Switch already are enabled."},
			wantEnabled: map[string]bool{"1": true},
		},
		{
			name:     "unknown port",
			args:     []string{"ports", "enable", "Core Switch", "toaster"},
			wantCode: 1,
			wants:    []string{`The device "Core Switch" has no port named "toaster".`},
		},
		{
			name:     "missing port",
			args:     []string{"ports", "disable", "Core Switch"},
			wantCode: 1,
			wants:    []string{"`unifi ports disable` takes two arguments: <device> <ports>."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			expect(t, run(t, env, tc.args...), tc.wantCode, tc.wants...)

			for reference, want := range tc.wantEnabled {
				if after := port(t, env, tc.args[2], reference); after.Enabled != want {
					t.Errorf("port %s enabled = %t, want %t", reference, after.Enabled, want)
				}
			}
		})
	}
}

func TestConfirmationNeedsATerminal(t *testing.T) {
	t.Parallel()

	// Without a terminal a prompt can never be answered, whatever is on
	// standard input: scripts must pass --yes.
	env := clitest.New(t)
	env.Stdin = "y\n"

	expect(t, run(t, env, "ports", "disable", "Core Switch", "Printer"), 1, "no terminal is attached to ask")
}
