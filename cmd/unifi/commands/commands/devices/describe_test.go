package devices_test

import (
	"testing"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

func TestDescribe(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		args     []string
		wantCode int
		wants    []string
	}{
		{
			name: "switch shows the faceplate and the poe summary",
			args: []string{"devices", "describe", "Core Switch"},
			wants: []string{
				"Core Switch", "Online", "Identity", "USW Pro Max 24 PoE", "System", "7.2.123", "Load", "CPU", "Memory",
				"Dream Machine Pro Max #11, 10 GbE", "Ports", "18/26 up · PoE 68.9 W", "68.9 W in use across 6 ports",
				"38.5 W on port 18 Office Switch",
			},
		},
		{
			name:  "access point shows its radios",
			args:  []string{"devices", "describe", "AP Living Room"},
			wants: []string{"Access point", "Radios", "BAND", "UTILIZATION", "SATISFACTION", "2.4 GHz", "6 GHz", "160 MHz", "Core Switch #17, 2.5 GbE"},
		},
		{
			name:  "update waiting",
			args:  []string{"devices", "describe", "Office Switch"},
			wants: []string{"update available", "2.1.6 → 2.1.8"},
		},
		{
			name:  "by ip address",
			args:  []string{"devices", "describe", "192.168.1.1"},
			wants: []string{"Dream Machine Pro Max", "Gateway"},
		},
		{
			name:     "missing argument",
			args:     []string{"devices", "describe"},
			wantCode: 1,
			wants:    []string{"`unifi devices describe` takes one argument: <device>."},
		},
		{
			name:     "unknown device",
			args:     []string{"devices", "describe", "toaster"},
			wantCode: 1,
			wants:    []string{`No device matches "toaster".`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			expect(t, run(t, clitest.New(t), tc.args...), tc.wantCode, tc.wants...)
		})
	}
}

func TestDescribeStructured(t *testing.T) {
	t.Parallel()

	var device api.Device

	decode(t, run(t, clitest.New(t), "devices", "describe", "AP Living Room", "-o", "json"), &device)

	if device.Type != api.DeviceAccessPoint || len(device.Radios) != 3 {
		t.Errorf("described a %q with %d radios, want an access point with 3", device.Type, len(device.Radios))
	}
}

func TestDescribeFollowsTheTerminalWidth(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	env.Environment["COLUMNS"] = "60"

	result := run(t, env, "devices", "describe", "AP Living Room")
	expect(t, result, 0, "Radios", "SATISFACTION")

	for _, line := range splitLines(result.Stdout) {
		if len([]rune(line)) > 60 {
			t.Errorf("a line is wider than the 60-column terminal: %q", line)
		}
	}
}
