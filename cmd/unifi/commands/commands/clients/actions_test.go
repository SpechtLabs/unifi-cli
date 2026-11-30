package clients_test

import (
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

// blocked is the client the fixture starts with blocked.
const blocked = "Unknown ESP Device"

func TestActions(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		args         []string
		wantCode     int
		wants        []string
		wantCommands []string
	}{
		{
			name:     "blocking a connected client asks first",
			args:     []string{"clients", "block", "iPad Air"},
			wantCode: 1,
			wants:    []string{"This action needs confirmation"},
		},
		{
			name:         "block with --yes",
			args:         []string{"clients", "block", "iPad Air", "--yes"},
			wants:        []string{"Blocked iPad Air."},
			wantCommands: []string{"block-sta"},
		},
		{
			name:  "blocking a blocked client changes nothing, says so and does not ask",
			args:  []string{"clients", "block", blocked},
			wants: []string{blocked + " is already blocked."},
		},
		{
			name:         "several clients, one of them already blocked",
			args:         []string{"clients", "block", "iPad Air", blocked, "Kindle", "--yes"},
			wants:        []string{"Blocked iPad Air.", blocked + " is already blocked.", "Blocked Kindle."},
			wantCommands: []string{"block-sta", "block-sta"},
		},
		{
			name:         "unblock",
			args:         []string{"clients", "unblock", blocked},
			wants:        []string{"Unblocked " + blocked + "."},
			wantCommands: []string{"unblock-sta"},
		},
		{
			name:  "unblocking a client that is not blocked changes nothing",
			args:  []string{"clients", "unblock", "iPad Air"},
			wants: []string{"iPad Air is not blocked."},
		},
		{
			name:         "reconnect needs no confirmation",
			args:         []string{"clients", "reconnect", "iPad Air", "Pixel 9 Pro"},
			wants:        []string{"Asked iPad Air to reconnect.", "Asked Pixel 9 Pro to reconnect."},
			wantCommands: []string{"kick-sta", "kick-sta"},
		},
		{
			name:     "reconnecting a blocked client is impossible",
			args:     []string{"clients", "reconnect", blocked},
			wantCode: 1,
			wants:    []string{`The client "` + blocked + `" is blocked, so it cannot reconnect.`, "unifi clients unblock"},
		},
		{
			name:     "an unknown name among several stops the command before anything is done",
			args:     []string{"clients", "reconnect", "iPad Air", "toaster"},
			wantCode: 1,
			wants:    []string{`No client matches "toaster".`},
		},
		{
			name:     "forget always asks",
			args:     []string{"clients", "forget", blocked},
			wantCode: 1,
			wants:    []string{"This action needs confirmation"},
		},
		{
			name:         "forget with -y",
			args:         []string{"clients", "forget", blocked, "-y"},
			wants:        []string{"Forgot " + blocked + "."},
			wantCommands: []string{"forget-sta"},
		},
		{
			name:         "every mutating verb accepts --yes, also when it never asks",
			args:         []string{"clients", "unblock", blocked, "--yes"},
			wants:        []string{"Unblocked"},
			wantCommands: []string{"unblock-sta"},
		},
		{
			name:     "unknown client",
			args:     []string{"clients", "block", "toaster", "--yes"},
			wantCode: 1,
			wants:    []string{`No client matches "toaster".`},
		},
		{
			name:     "no client",
			args:     []string{"clients", "block"},
			wantCode: 1,
			wants:    []string{"`unifi clients block` needs at least one client."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			expect(t, run(t, env, tc.args...), tc.wantCode, tc.wants...)

			received := env.Controller.Actions()

			commands := make([]string, 0, len(received))
			for _, action := range received {
				commands = append(commands, action.Command)
			}

			if len(commands) != len(tc.wantCommands) {
				t.Fatalf("the controller received %v, want %v", commands, tc.wantCommands)
			}

			for index, want := range tc.wantCommands {
				if commands[index] != want {
					t.Errorf("the controller received %v, want %v", commands, tc.wantCommands)
				}
			}
		})
	}
}

func TestActionResults(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	var results []support.ActionResult

	decode(t, run(t, env, "clients", "block", "iPad Air", blocked, "--yes", "-o", "json"), &results)

	if len(results) != 2 {
		t.Fatalf("results = %+v, want two", results)
	}

	done, unchanged := results[0], results[1]

	if done.Status != support.StatusOK || done.Action != "block" || done.Target.Kind != support.TargetClient ||
		done.Target.Name != "iPad Air" || done.Target.MAC == "" || len(done.Changes) != 1 || done.Message != "Blocked iPad Air." {
		t.Errorf("the result of a block = %+v", done)
	}

	if unchanged.Status != support.StatusUnchanged || unchanged.Changes == nil || len(unchanged.Changes) != 0 ||
		unchanged.Message != blocked+" is already blocked." {
		t.Errorf("the result of a block that had nothing to do = %+v", unchanged)
	}

	// One name gives a list of one: the shape does not depend on the count.
	var single []support.ActionResult

	decode(t, run(t, env, "clients", "unblock", blocked, "-o", "json"), &single)

	if len(single) != 1 || single[0].Action != "unblock" {
		t.Errorf("single = %+v", single)
	}

	// A verb with exactly one target gives one object.
	var forgotten support.ActionResult

	decode(t, run(t, env, "clients", "forget", "Kindle", "--yes", "-o", "json"), &forgotten)

	if forgotten.Status != support.StatusOK || forgotten.Action != "forget" || forgotten.Target.Name != "Kindle" {
		t.Errorf("forgotten = %+v", forgotten)
	}
}

func TestSeveralClientsGoOnPastOneThatCannotBeActedOn(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	result := run(t, env, "clients", "reconnect", "iPad Air", blocked, "Pixel 9 Pro")
	if result.Code != support.ExitError {
		t.Fatalf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", result.Code, support.ExitError, result.Stdout, result.Stderr)
	}

	flat := strings.Join(strings.Fields(result.Stdout), " ")
	for _, want := range []string{"✓ Asked iPad Air to reconnect.", "is blocked, so it cannot reconnect.", "✓ Asked Pixel 9 Pro to reconnect."} {
		if !strings.Contains(flat, want) {
			t.Errorf("the report lacks %q:\n%s", want, result.Stdout)
		}
	}

	if actions := env.Controller.Actions(); len(actions) != 2 {
		t.Errorf("the controller received %+v, want the two clients that are connected", actions)
	}

	var results []support.ActionResult

	structured := run(t, clitest.New(t), "clients", "reconnect", "iPad Air", blocked, "-o", "json")
	if structured.Code != support.ExitError {
		t.Errorf("the structured run exited %d, want %d", structured.Code, support.ExitError)
	}

	structured.Code = 0
	decode(t, structured, &results)

	if len(results) != 2 || results[0].Status != support.StatusOK || results[1].Status != support.StatusFailed {
		t.Errorf("results = %+v, want one reconnected and one failed", results)
	}
}
