package devices_test

import (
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
			name:     "adopt an adopted device",
			args:     []string{"devices", "adopt", "Core Switch"},
			wantCode: 1,
			wants:    []string{`The device "Core Switch" is already adopted.`, "unifi devices get --pending"},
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
			wants:    []string{"`unifi devices restart` takes one argument: <device>."},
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

	var result support.Result

	decode(t, run(t, clitest.New(t), "devices", "restart", "AP Office", "--yes", "-o", "json"), &result)

	if result.Status != "ok" || result.Message != "Restarting AP Office." {
		t.Errorf("result = %+v", result)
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
