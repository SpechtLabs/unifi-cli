package shell_test

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/shell"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// build returns the command under test on the wired application.
func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{shell.NewCommand(shell.WithApp(application))}
}

func TestCommandsFlag(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		code     int
		stdout   []string
		stderr   []string
		noStdout []string
	}{
		{
			name:   "show devices lists the fixture",
			args:   []string{"shell", "-c", "show devices"},
			stdout: []string{"Core Switch", "NAME", "STATE"},
		},
		{
			name:   "abbreviations and aliases",
			args:   []string{"sh", "-c", "sh int Core Switch status"},
			stdout: []string{"PORT", "NAS", "connected"},
		},
		{
			name:     "include filter keeps matching lines only",
			args:     []string{"shell", "-c", "show interfaces 'Core Switch' status | include NAS"},
			stdout:   []string{"NAS"},
			noStdout: []string{"PORT"},
		},
		{
			name:   "json filter prints data",
			args:   []string{"console", "-c", "show sites | json"},
			stdout: []string{`"name": "Default"`},
		},
		{
			name:   "another site through the global flag",
			args:   []string{"shell", "--site", "Lake House", "-c", "show version"},
			stdout: []string{"Lake House"},
		},
		{
			name:   "an invalid command fails with its line number",
			args:   []string{"shell", "-c", "show version", "-c", "show bogus"},
			code:   1,
			stdout: []string{"UniFi Network"},
			stderr: []string{"Line 2 of --command failed", "bogus"},
		},
		{
			name:   "a confirmation needs --yes",
			args:   []string{"shell", "-c", "reload 'Core Switch'"},
			code:   1,
			stderr: []string{"needs confirmation", "--yes"},
		},
		{
			name:   "--yes confirms",
			args:   []string{"shell", "--yes", "-c", "reload 'Core Switch'"},
			stdout: []string{"Core Switch is restarting."},
		},
		{
			name:   "a question mark prints context help and succeeds",
			args:   []string{"shell", "-c", "?"},
			stdout: []string{"show", "configure", "Show running system information"},
		},
		{
			name:   "a question mark after a prefix lists what follows",
			args:   []string{"shell", "-c", "show firewall ?"},
			stdout: []string{"zones", "policies"},
		},
		{
			name:     "guidance for the prompt is not printed in a script",
			args:     []string{"shell", "-c", "conf t", "-c", "network IoT", "-c", "vlan 42", "-c", "commit"},
			stdout:   []string{`Network "IoT" updated.`},
			noStdout: []string{"Enter configuration commands", "Staged:"},
		},
		{
			name:   "a failing first line changed nothing",
			args:   []string{"shell", "-c", "bogus"},
			code:   1,
			stderr: []string{"Line 1 of --command failed", "Nothing was changed."},
		},
		{
			name:   "devices are listed like `unifi devices get`",
			args:   []string{"shell", "-c", "show devices"},
			stdout: []string{"Online", "Offline", "Pending"},
		},
		{
			name:   "a mistyped name creates nothing and fails",
			args:   []string{"shell", "-c", "conf t", "-c", "network Typo"},
			code:   1,
			stderr: []string{`leaves the new network "Typo" without creating it`, "`commit`"},
		},
		{
			name:   "staged changes are never applied without commit",
			args:   []string{"shell", "-c", "conf t", "-c", "network IoT", "-c", "vlan 33"},
			code:   1,
			stderr: []string{"without applying its 1 staged change", "--command ended after line 3"},
		},
		{
			name:   "the reason behind a failing line is shown",
			args:   []string{"shell", "-c", "show running-config wifi-typo"},
			code:   1,
			stderr: []string{"Line 1 of --command failed", `"wifi-typo" is not a known kind`, "Use one of"},
		},
		{
			name:   "shutdown asks, and a script cannot answer",
			args:   []string{"shell", "-c", "conf t", "-c", "interface 'Core Switch' Printer", "-c", "shutdown"},
			code:   1,
			stderr: []string{"needs confirmation", "--yes"},
		},
		{
			name:   "shutdown with --yes",
			args:   []string{"shell", "--yes", "-c", "conf t", "-c", "interface 'Core Switch' Printer", "-c", "shutdown"},
			stdout: []string{"shut down."},
		},
		{
			name:     "text filters select the records of json",
			args:     []string{"shell", "-c", "show networks | include IoT | json"},
			stdout:   []string{`"name": "IoT"`},
			noStdout: []string{`"name": "Trusted"`, `"name": "Guest"`},
		},
		{
			name:   "positional arguments are rejected",
			args:   []string{"shell", "show", "devices"},
			code:   1,
			stderr: []string{"show"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := clitest.New(t)
			result := env.RunCommands(t, build, tc.args...)

			if result.Code != tc.code {
				t.Fatalf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", result.Code, tc.code, result.Stdout, result.Stderr)
			}

			for _, want := range tc.stdout {
				if !strings.Contains(result.Stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
				}
			}

			for _, want := range tc.stderr {
				if !strings.Contains(result.Stderr, want) {
					t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
				}
			}

			for _, unwanted := range tc.noStdout {
				if strings.Contains(result.Stdout, unwanted) {
					t.Errorf("stdout holds %q:\n%s", unwanted, result.Stdout)
				}
			}
		})
	}
}

func TestScriptFromStandardInput(t *testing.T) {
	env := clitest.New(t)
	env.Stdin = strings.Join([]string{
		"! rename the printer's port and take its power away",
		"conf t",
		"interface 'Core Switch' Printer",
		"description Laser Printer",
		"poe off",
		"end",
		"",
	}, "\n")

	configured := env.RunCommands(t, build, "shell")
	if configured.Code != 0 {
		t.Fatalf("script failed with code %d:\n%s\n%s", configured.Code, configured.Stdout, configured.Stderr)
	}

	for _, want := range []string{`renamed to "Laser Printer"`, "PoE off."} {
		if !strings.Contains(configured.Stdout, want) {
			t.Errorf("script output lacks %q:\n%s", want, configured.Stdout)
		}
	}

	shown := env.RunCommands(t, build, "shell", "-c", "show interface 'Core Switch' 'Laser Printer'")
	if shown.Code != 0 {
		t.Fatalf("show failed with code %d:\n%s\n%s", shown.Code, shown.Stdout, shown.Stderr)
	}

	for _, want := range []string{"(Laser Printer)", "PoE", "off"} {
		if !strings.Contains(shown.Stdout, want) {
			t.Errorf("the port does not reflect the script, lacking %q:\n%s", want, shown.Stdout)
		}
	}
}

func TestScriptStopsAtTheFirstError(t *testing.T) {
	env := clitest.New(t)
	env.Stdin = "conf t\ninterface 'Core Switch' NAS\npoe sideways\ndescription Never\n"

	result := env.RunCommands(t, build, "shell")
	if result.Code != 1 {
		t.Fatalf("exit code = %d, want 1\n%s\n%s", result.Code, result.Stdout, result.Stderr)
	}

	if !strings.Contains(result.Stderr, "Line 3 of standard input failed") {
		t.Errorf("the error does not name the line:\n%s", result.Stderr)
	}

	shown := env.RunCommands(t, build, "shell", "-c", "show interfaces 'Core Switch' status")
	if strings.Contains(shown.Stdout, "Never") {
		t.Errorf("a line after the failing one was applied:\n%s", shown.Stdout)
	}
}

func TestScriptStagesAndCommitsResources(t *testing.T) {
	env := clitest.New(t)
	env.Stdin = "configure terminal\nnetwork IoT\nvlan 42\ncommit\n"

	result := env.RunCommands(t, build, "shell")
	if result.Code != 0 {
		t.Fatalf("script failed with code %d:\n%s\n%s", result.Code, result.Stdout, result.Stderr)
	}

	if !strings.Contains(result.Stdout, `Network "IoT" updated.`) {
		t.Errorf("the commit did not apply the staged change:\n%s", result.Stdout)
	}

	shown := env.RunCommands(t, build, "shell", "-c", "show vlans | include IoT")
	if !strings.Contains(shown.Stdout, "42") {
		t.Errorf("the network does not carry the new VLAN:\n%s", shown.Stdout)
	}
}

func TestOutputFormat(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		code   int
		stdout []string
		stderr []string
	}{
		{
			name:   "json is rejected and the filter is named",
			args:   []string{"shell", "--output", "json", "-c", "show clients"},
			code:   1,
			stderr: []string{"`--output json` does not apply", "| json", "`text` and `wide`"},
		},
		{
			name:   "yaml is rejected",
			args:   []string{"shell", "-o", "yaml", "-c", "show clients"},
			code:   1,
			stderr: []string{"`--output yaml` does not apply", "| json"},
		},
		{
			name:   "text is accepted",
			args:   []string{"shell", "--output", "text", "-c", "show devices"},
			stdout: []string{"Core Switch"},
		},
		{
			name:   "wide is accepted",
			args:   []string{"shell", "--output", "wide", "-c", "show devices"},
			stdout: []string{"Core Switch"},
		},
		{
			name:   "the json filter is the way to JSON",
			args:   []string{"shell", "-c", "show devices | json"},
			stdout: []string{`"name": "Core Switch"`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := clitest.New(t)
			result := env.RunCommands(t, build, tc.args...)

			if result.Code != tc.code {
				t.Fatalf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", result.Code, tc.code, result.Stdout, result.Stderr)
			}

			if tc.code != 0 && result.Stdout != "" {
				t.Errorf("a rejected format still printed to stdout:\n%s", result.Stdout)
			}

			for _, want := range tc.stdout {
				if !strings.Contains(result.Stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
				}
			}

			for _, want := range tc.stderr {
				if !strings.Contains(strings.Join(strings.Fields(result.Stderr), " "), want) {
					t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
				}
			}
		})
	}
}

// A mistyped name in a script must leave the controller untouched.
func TestScriptTypoCreatesNothing(t *testing.T) {
	env := clitest.New(t)

	failed := env.RunCommands(t, build, "shell", "-c", "conf t", "-c", "network Typo")
	if failed.Code != 1 {
		t.Fatalf("exit code = %d, want 1\n%s\n%s", failed.Code, failed.Stdout, failed.Stderr)
	}

	listed := env.RunCommands(t, build, "shell", "-c", "show networks")
	if strings.Contains(listed.Stdout, "Typo") {
		t.Errorf("the mistyped network exists:\n%s", listed.Stdout)
	}
}

// Every example of the help must run as it is written.
func TestHelpExamplesRun(t *testing.T) {
	env := clitest.New(t)

	help := env.RunCommands(t, build, "shell", "--help")
	if !strings.Contains(help.Stdout, `printf 'conf t\nnetwork IoT\nvlan 30\ncommit\n' | unifi shell`) {
		t.Fatalf("the help lacks the script example with its commit:\n%s", help.Stdout)
	}

	env.Stdin = "conf t\nnetwork IoT\nvlan 30\ncommit\n"

	scripted := env.RunCommands(t, build, "shell")
	if scripted.Code != 0 || !strings.Contains(scripted.Stdout, `Network "IoT" updated.`) {
		t.Errorf("the script example fails (code %d):\n%s\n%s", scripted.Code, scripted.Stdout, scripted.Stderr)
	}

	env.Stdin = ""

	shown := env.RunCommands(t, build, "shell", "-c", "show interfaces 'Core Switch'")
	if shown.Code != 0 {
		t.Errorf("the show example fails:\n%s", shown.Stderr)
	}

	inShell := env.RunCommands(t, build, "shell", "-c", "help")
	if !strings.Contains(inShell.Stdout, "`commit`, `end`") {
		t.Errorf("the in-shell help has no example with commit:\n%s", inShell.Stdout)
	}
}

func TestNetworksShowTheirSubnets(t *testing.T) {
	env := clitest.New(t)

	listed := env.RunCommands(t, build, "shell", "-c", "show networks")
	if listed.Code != 0 || !strings.Contains(listed.Stdout, "192.168.20.") {
		t.Errorf("`show networks` shows no subnets (code %d):\n%s\n%s", listed.Code, listed.Stdout, listed.Stderr)
	}
}

func TestRedirectionInAScript(t *testing.T) {
	env := clitest.New(t)

	result := env.RunCommands(t, build, "shell", "-c", "show clients > clients.txt")
	if result.Code != 1 || !strings.Contains(result.Stderr, "no output redirection") {
		t.Errorf("code %d:\n%s", result.Code, result.Stderr)
	}
}
