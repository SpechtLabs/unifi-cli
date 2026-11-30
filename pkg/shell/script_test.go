package shell_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	unifimocks "github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/shell"
)

// failingWriter fails every write.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("closed pipe")
}

func TestRunScript(t *testing.T) {
	cases := []struct {
		name      string
		script    string
		assumeYes bool
		output    []string
		lacks     []string
		wantErr   []string
		line      int
		patches   int
		actions   int
		updates   int
		mode      shell.ModeKind
	}{
		{
			name:   "show commands print their output in order",
			script: "show version\nshow sites\n",
			output: []string{"10.0.160", "Lake House"},
			mode:   shell.ModeExec,
		},
		{
			name:    "a configuration script",
			script:  "! take power from the NAS\nconf t\n\ninterface 'Core Switch' NAS\n  poe off\n  description Storage\nend\nshow interfaces Core Storage\n",
			output:  []string{"PoE off.", `renamed to "Storage".`, "Core Switch port 3 (Storage)"},
			lacks:   []string{"Enter configuration commands"},
			patches: 2,
			mode:    shell.ModeExec,
		},
		{
			name:    "the end of the script leaves the modes and commits",
			script:  "conf t\nnetwork IoT\nvlan 30",
			output:  []string{"~ vlanId: 20 -> 30", `Network "IoT" updated.`},
			lacks:   []string{"Staged:", "Enter configuration commands"},
			updates: 1,
			mode:    shell.ModeExec,
		},
		{
			name:    "the script stops at the first failing line",
			script:  "conf t\ninterface Core NAS\npoe sideways\ndescription Never\n",
			wantErr: []string{"Line 3 of the test failed (`poe sideways`)", "sideways", "The script stopped at this line. Nothing was changed."},
			line:    3,
			mode:    shell.ModeInterface,
		},
		{
			name:    "a failing command stops the script",
			script:  "show version\nreload Nowhere\nshow sites\n",
			output:  []string{"10.0.160"},
			lacks:   []string{"Lake House"},
			wantErr: []string{"Line 2 of the test failed", `No device matches "Nowhere".`},
			line:    2,
			mode:    shell.ModeExec,
		},
		{
			name:    "a confirmation fails without assume yes",
			script:  "reload Core\nshow sites\n",
			lacks:   []string{"Lake House"},
			wantErr: []string{"Line 1 of the test failed", "needs confirmation", "`--yes`"},
			line:    1,
			mode:    shell.ModeExec,
		},
		{
			name:      "assume yes confirms",
			script:    "reload Core\nshow sites\n",
			assumeYes: true,
			output:    []string{"Core Switch is restarting.", "Lake House"},
			actions:   1,
			mode:      shell.ModeExec,
		},
		{
			name:    "a failure after a change says that changes were applied",
			script:  "conf t\ninterface Core NAS\npoe auto\npoe sideways\n",
			output:  []string{"PoE auto."},
			wantErr: []string{"Line 4 of the test failed", "the changes made before it were applied"},
			line:    4,
			patches: 1,
			mode:    shell.ModeInterface,
		},
		{
			name:    "a failing first line changed nothing",
			script:  "bogus\n",
			wantErr: []string{"Line 1 of the test failed", "Nothing was changed."},
			line:    1,
			mode:    shell.ModeExec,
		},
		{
			name:   "a question mark alone lists the commands",
			script: "?\n",
			output: []string{"show", "Show running system information", "configure", "exit"},
			mode:   shell.ModeExec,
		},
		{
			name:   "a question mark after a word lists what follows",
			script: "show firewall ?\nshow version\n",
			output: []string{"zones", "policies", "10.0.160"},
			mode:   shell.ModeExec,
		},
		{
			name:   "a question mark after a partial word narrows the list",
			script: "sh?\n",
			output: []string{"show"},
			lacks:  []string{"configure"},
			mode:   shell.ModeExec,
		},
		{
			name:   "help lists known names without a prior command",
			script: "reload ?\n",
			output: []string{"<device>", `"Core Switch"`},
			mode:   shell.ModeExec,
		},
		{
			name:   "help follows the mode",
			script: "conf t\ninterface Core NAS\npoe ?\n",
			output: []string{"passthrough", "cycle"},
			mode:   shell.ModeExec,
		},
		{
			name:    "a question mark inside quotes is text",
			script:  "conf t\ninterface Core NAS\ndescription \"Why?\"\n",
			output:  []string{`renamed to "Why?".`},
			patches: 1,
			mode:    shell.ModeExec,
		},
		{
			name:    "help after something invalid fails",
			script:  "show bogus ?\n",
			wantErr: []string{"Line 1 of the test failed", "Nothing can follow", "Nothing was changed."},
			line:    1,
			mode:    shell.ModeExec,
		},
		{
			name:   "quit ends the script early",
			script: "show version\nquit\nshow sites\n",
			output: []string{"10.0.160"},
			lacks:  []string{"Lake House"},
			mode:   shell.ModeExec,
		},
		{
			name:   "an empty script does nothing",
			script: "",
			mode:   shell.ModeExec,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, backend := newShell(t)

			var output strings.Builder

			scriptErr := engine.RunScript(t.Context(), strings.NewReader(tc.script), &output,
				shell.ScriptOptions{AssumeYes: tc.assumeYes, Source: "the test"})

			assertContains(t, output.String(), tc.output...)
			assertLacks(t, output.String(), tc.lacks...)

			if len(tc.wantErr) == 0 && scriptErr != nil {
				t.Fatalf("the script failed: %v", scriptErr)
			}

			if len(tc.wantErr) > 0 {
				if scriptErr == nil {
					t.Fatalf("the script succeeded:\n%s", output.String())
				}

				assertContains(t, scriptErr.Error()+"\n"+strings.Join(scriptErr.Advice(), "\n"), tc.wantErr...)

				var position shell.ScriptError
				if !errors.As(scriptErr, &position) || position.Number != tc.line {
					t.Errorf("the error names line %d, want %d", position.Number, tc.line)
				}
			}

			if got := len(calls(backend, unifimocks.MethodSetPort)); got != tc.patches {
				t.Errorf("SetPort calls = %d, want %d", got, tc.patches)
			}

			if got := len(calls(backend, unifimocks.MethodDeviceAction)); got != tc.actions {
				t.Errorf("DeviceAction calls = %d, want %d", got, tc.actions)
			}

			if got := len(calls(backend, unifimocks.MethodUpdateResource)); got != tc.updates {
				t.Errorf("UpdateResource calls = %d, want %d", got, tc.updates)
			}

			if engine.Mode() != tc.mode {
				t.Errorf("mode after the script = %s, want %s", engine.Mode(), tc.mode)
			}

			if engine.Pending() {
				t.Errorf("a confirmation is still pending after the script")
			}
		})
	}
}

func TestRunScriptWriteFailure(t *testing.T) {
	engine, _ := newShell(t)

	scriptErr := engine.RunScript(t.Context(), strings.NewReader("show version\n"), failingWriter{}, shell.ScriptOptions{Source: "the test"})
	if scriptErr == nil {
		t.Fatalf("a failing writer went unnoticed")
	}

	if len(scriptErr.Advice()) == 0 {
		t.Errorf("the write error carries no advice")
	}
}

func TestCanceledCommand(t *testing.T) {
	engine, backend := newShell(t)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	backend.Controller.DevicesFunc = func(context.Context, api.Site) ([]api.Device, humane.Error) {
		cancel()
		return nil, failure("context canceled")
	}

	result := engine.Execute(ctx, "show devices")
	if result.Err == nil {
		t.Fatalf("a canceled command succeeded")
	}

	assertContains(t, result.Problem, "% The command was interrupted.")
}
