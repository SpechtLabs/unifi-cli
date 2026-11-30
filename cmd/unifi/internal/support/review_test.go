package support_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// COLUMNS and LINES size the output; they do not turn a pipe into a
// terminal. `unifi dashboard | cat` with COLUMNS set must not start a
// full-screen program.
func TestInteractiveNeedsRealTerminals(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	env.Environment["COLUMNS"] = "132"
	env.Environment["LINES"] = "43"

	cmd := &cobra.Command{Use: "unifi"}
	support.AddGlobalFlags(cmd)
	cmd.SetContext(t.Context())
	cmd.SetIn(strings.NewReader(""))
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	scope, scopeErr := support.Begin(cmd, env.App())
	if scopeErr != nil {
		t.Fatalf("Begin: %v", scopeErr)
	}

	if scope.Width != 132 || scope.Height != 43 {
		t.Errorf("size %dx%d, want the 132x43 of COLUMNS and LINES", scope.Width, scope.Height)
	}

	if scope.Interactive {
		t.Errorf("a scope on pipes is interactive because COLUMNS is set")
	}

	if scope.Prompter(nil) != nil {
		t.Errorf("a scope on pipes offers to ask questions")
	}

	if requireErr := scope.RequireTerminal("--watch"); requireErr == nil {
		t.Errorf("a full-screen view was allowed on pipes")
	}
}

func TestErrorWidth(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		columns string
		want    int
	}{
		{name: "unknown width", want: 100},
		{name: "a usual terminal", columns: "96", want: 96},
		{name: "a narrow terminal is not wrapped below 60", columns: "42", want: 60},
		{name: "a wide terminal is not wrapped above 120", columns: "200", want: 120},
		{name: "nonsense is ignored", columns: "wide", want: 100},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			if tc.columns != "" {
				env.Environment["COLUMNS"] = tc.columns
			}

			if got := support.ErrorWidth(&bytes.Buffer{}, env.App()); got != tc.want {
				t.Errorf("ErrorWidth = %d, want %d", got, tc.want)
			}
		})
	}

	t.Run("an error wraps at the terminal's width", func(t *testing.T) {
		t.Parallel()

		env := clitest.New(t)
		env.Environment["COLUMNS"] = "64"

		result := env.RunCommands(t, func(*app.App) []*cobra.Command {
			return []*cobra.Command{{
				Use:  "fail",
				Args: support.ExactArgs("a rather long name of an argument that makes the message wrap"),
				RunE: func(*cobra.Command, []string) error { return nil },
			}}
		}, "fail")

		for line := range strings.SplitSeq(result.Stderr, "\n") {
			if len([]rune(line)) > 64 && strings.Contains(strings.TrimSpace(line), " ") && len(strings.Fields(line)) > 2 {
				t.Errorf("a line is wider than the terminal: %q", line)
			}
		}

		if strings.Count(result.Stderr, "\n") < 4 {
			t.Errorf("the message did not wrap:\n%s", result.Stderr)
		}
	})
}

func TestCompleteNoFiles(t *testing.T) {
	t.Parallel()

	none := func(cmd *cobra.Command) bool {
		if cmd.ValidArgsFunction == nil {
			return false
		}

		names, directive := cmd.ValidArgsFunction(cmd, nil, "")

		return len(names) == 0 && directive == cobra.ShellCompDirectiveNoFileComp
	}

	run := func(*cobra.Command, []string) error { return nil }
	own := func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return []string{"nas"}, cobra.ShellCompDirectiveNoFileComp
	}

	root := support.Structural(&cobra.Command{Use: "unifi"})
	subject := support.Structural(&cobra.Command{Use: "things"})
	noArguments := &cobra.Command{Use: "version", Args: cobra.NoArgs, RunE: run}
	noNames := &cobra.Command{Use: "current", Args: support.ExactArgs(), RunE: run}
	oneArgument := &cobra.Command{Use: "describe <thing>", Args: support.ExactArgs("thing"), RunE: run}
	optionalArgument := &cobra.Command{Use: "get [thing]", Args: support.RangeArgs(0, "thing"), RunE: run}
	withCompletion := &cobra.Command{Use: "use", Args: cobra.NoArgs, ValidArgsFunction: own, RunE: run}
	withValidArgs := &cobra.Command{Use: "init", Args: cobra.NoArgs, ValidArgs: []string{"zsh"}, RunE: run}
	anything := &cobra.Command{Use: "exec", RunE: run}

	subject.AddCommand(noNames, oneArgument, optionalArgument, withCompletion)
	root.AddCommand(subject, noArguments, withValidArgs, anything)

	support.CompleteNoFiles(root)

	cases := []struct {
		name string
		cmd  *cobra.Command
		want bool
	}{
		{name: "a command without arguments completes nothing", cmd: noArguments, want: true},
		{name: "so does one validated without names", cmd: noNames, want: true},
		{name: "a structural parent completes its verbs and no files", cmd: subject, want: true},
		{name: "the root too", cmd: root, want: true},
		{name: "a command with a required argument is left alone", cmd: oneArgument},
		{name: "a command with an optional argument is left alone", cmd: optionalArgument},
		{name: "a command without a validator is left alone", cmd: anything},
	}

	for _, tc := range cases {
		if got := none(tc.cmd); got != tc.want {
			t.Errorf("%s: completes nothing = %t, want %t", tc.name, got, tc.want)
		}
	}

	if names, _ := withCompletion.ValidArgsFunction(withCompletion, nil, ""); len(names) != 1 {
		t.Errorf("a command's own completion was replaced")
	}

	if withValidArgs.ValidArgsFunction != nil {
		t.Errorf("a command with a fixed list of arguments got a completion function")
	}
}

func TestSwitchFollowedByItsValue(t *testing.T) {
	t.Parallel()

	build := func(*app.App) []*cobra.Command {
		set := &cobra.Command{Use: "set <name>", Args: support.ExactArgs("name"), RunE: func(*cobra.Command, []string) error { return nil }}
		set.Flags().Bool("enabled", false, "enable it")
		set.Flags().Bool("isolated", false, "isolate it")
		set.Flags().String("note", "", "a note")

		subject := support.Structural(&cobra.Command{Use: "networks"})
		subject.AddCommand(set)

		return []*cobra.Command{subject}
	}

	cases := []struct {
		name     string
		args     []string
		wantCode int
		want     string
		reject   string
	}{
		{name: "a switch with false as a separate word", args: []string{"networks", "set", "IoT", "--enabled", "false"}, wantCode: 1, want: "`--enabled` is a switch: write `--enabled=false`.", reject: "takes one argument"},
		{name: "off means false", args: []string{"networks", "set", "IoT", "--isolated", "off"}, wantCode: 1, want: "`--isolated` is a switch: write `--isolated=false`."},
		{name: "yes means true", args: []string{"networks", "set", "IoT", "--enabled", "YES"}, wantCode: 1, want: "write `--enabled=true`"},
		{name: "the equals form works", args: []string{"networks", "set", "IoT", "--enabled=false"}},
		{name: "a second argument that is not a switch value is counted as usual", args: []string{"networks", "set", "IoT", "Guest", "--enabled"}, wantCode: 1, want: "takes one argument: <name>", reject: "is a switch"},
		{name: "a boolean word without any switch is counted as usual", args: []string{"networks", "set", "IoT", "false", "--note", "x"}, wantCode: 1, want: "takes one argument: <name>", reject: "is a switch"},
		{name: "an object named like a boolean is fine on its own", args: []string{"networks", "set", "on", "--enabled"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := clitest.New(t).RunCommands(t, build, tc.args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code %d, want %d: %s", result.Code, tc.wantCode, result.Stderr)
			}

			if !strings.Contains(result.Stderr, tc.want) || (tc.reject != "" && strings.Contains(result.Stderr, tc.reject)) {
				t.Errorf("stderr wants %q and not %q:\n%s", tc.want, tc.reject, result.Stderr)
			}
		})
	}
}

func TestMutatingVerbsAcceptYes(t *testing.T) {
	t.Parallel()

	run := func(*cobra.Command, []string) error { return nil }

	root := support.Structural(&cobra.Command{Use: "unifi"})
	subject := support.Structural(&cobra.Command{Use: "devices"})
	adopt := &cobra.Command{Use: "adopt <device>", RunE: run}
	get := &cobra.Command{Use: "get", RunE: run}
	restart := &cobra.Command{Use: "restart <device>", RunE: run}
	support.AddYesFlag(restart)

	verbose := &cobra.Command{Use: "locate <device>", RunE: run}
	verbose.Flags().BoolP("yellow", "y", false, "a flag that already took -y")

	subject.AddCommand(adopt, get, restart, verbose)
	root.AddCommand(subject, &cobra.Command{Use: "apply", RunE: run}, &cobra.Command{Use: "version", RunE: run})

	support.MarkMutatingVerbs(root)
	support.MarkMutatingVerbs(root)

	cases := []struct {
		path string
		want bool
	}{
		{path: "devices adopt", want: true},
		{path: "devices restart", want: true},
		{path: "apply", want: true},
		{path: "devices get"},
		{path: "version"},
		{path: "devices"},
		{path: "devices locate", want: true},
	}

	for _, tc := range cases {
		cmd, _, findErr := root.Find(strings.Fields(tc.path))
		if findErr != nil {
			t.Fatalf("find %s: %v", tc.path, findErr)
		}

		if got := cmd.Flags().Lookup(support.FlagYes) != nil; got != tc.want {
			t.Errorf("`unifi %s` accepts --yes: %t, want %t", tc.path, got, tc.want)
		}
	}

	// A command that uses -y for something else gets --yes without it.
	if flag := verbose.Flags().ShorthandLookup("y"); flag == nil || flag.Name != "yellow" {
		t.Errorf("the command's own -y was taken over")
	}

	// A command that never asks takes the flag and carries on.
	root.SetArgs([]string{"devices", "adopt", "switch", "-y"})

	if executeErr := root.Execute(); executeErr != nil {
		t.Errorf("`devices adopt -y` failed: %v", executeErr)
	}
}

func TestConfirm(t *testing.T) {
	t.Parallel()

	const question = `Restart "Core Switch"?`

	cases := []struct {
		name       string
		flags      []string
		terminal   bool
		keys       string
		wantErr    bool
		wantCancel bool
		wantAdvice string
	}{
		{name: "--yes confirms without a terminal", flags: []string{"--yes"}},
		{name: "no terminal and no --yes refuses", wantErr: true, wantAdvice: "Pass `--yes` to confirm."},
		{name: "y confirms at once", terminal: true, keys: "y"},
		{name: "n declines", terminal: true, keys: "n", wantErr: true, wantAdvice: "answer `y`"},
		{name: "enter takes the default, which is no", terminal: true, keys: "\r", wantErr: true, wantAdvice: "answer `y`"},
		{name: "Ctrl-C aborts at once, as an interruption", terminal: true, keys: "\x03", wantErr: true, wantCancel: true},
		{name: "Esc aborts as well", terminal: true, keys: "\x1b", wantErr: true, wantCancel: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			env.Environment["COLUMNS"] = "80"

			cmd := &cobra.Command{Use: "restart"}
			support.AddGlobalFlags(cmd)
			support.AddYesFlag(cmd)
			cmd.SetContext(t.Context())
			cmd.SetIn(strings.NewReader(tc.keys))
			cmd.SetOut(&bytes.Buffer{})
			cmd.SetErr(&bytes.Buffer{})

			if parseErr := cmd.ParseFlags(tc.flags); parseErr != nil {
				t.Fatalf("parse: %v", parseErr)
			}

			scope, scopeErr := support.Begin(cmd, env.App())
			if scopeErr != nil {
				t.Fatalf("Begin: %v", scopeErr)
			}

			var prompter support.Prompter
			if tc.terminal {
				prompter = support.NewTerminalPrompter(scope)
			}

			confirmErr := scope.ConfirmWith(prompter, question)
			if (confirmErr != nil) != tc.wantErr {
				t.Fatalf("ConfirmWith error = %v, want an error: %t", confirmErr, tc.wantErr)
			}

			if confirmErr == nil {
				return
			}

			if canceled := errors.Is(confirmErr, context.Canceled); canceled != tc.wantCancel {
				t.Errorf("is an interruption: %t, want %t", canceled, tc.wantCancel)
			}

			if tc.wantCancel {
				var stderr bytes.Buffer
				if code := support.DisplayError(t.Context(), &stderr, env.App(), cmd, confirmErr); code != support.ExitCanceled {
					t.Errorf("exit code %d, want %d", code, support.ExitCanceled)
				}
			}

			if tc.wantAdvice != "" && !strings.Contains(strings.Join(confirmErr.Advice(), "\n"), tc.wantAdvice) {
				t.Errorf("advice %q lacks %q", confirmErr.Advice(), tc.wantAdvice)
			}
		})
	}
}

func TestProgress(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	var stdout, stderr bytes.Buffer

	cmd := &cobra.Command{Use: "unifi"}
	support.AddGlobalFlags(cmd)
	cmd.SetContext(t.Context())
	cmd.SetIn(strings.NewReader(""))
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)

	scope, scopeErr := support.Begin(cmd, env.App())
	if scopeErr != nil {
		t.Fatalf("Begin: %v", scopeErr)
	}

	// The streams are not a terminal: the handle works and draws nothing,
	// however long the wait is.
	progress := scope.Progress("Listing clients…")
	progress.Update("Listing devices…")
	time.Sleep(350 * time.Millisecond)

	if again := scope.Progress("Exporting 2 of 22 kinds…"); again != progress {
		t.Errorf("a second call started a second line instead of relabeling the first")
	}

	if printErr := scope.Print("the result"); printErr != nil {
		t.Fatalf("Print: %v", printErr)
	}

	progress.Stop()
	progress.Stop()
	scope.StopProgress()

	// A command's own line survives connecting: Session relabels nothing
	// and stops nothing when a line is already running.
	working := scope.Working("Listing clients")
	if _, sessionErr := scope.Session(); sessionErr != nil {
		t.Fatalf("Session: %v", sessionErr)
	}

	if after := scope.Progress("Listing clients…"); after != working {
		t.Errorf("Session stopped the command's own progress line")
	}

	working.Stop()

	var none *support.Progress
	none.Update("nothing")
	none.Stop()

	if stderr.Len() != 0 || stdout.String() != "the result\n" {
		t.Errorf("stdout %q, stderr %q; want only the result", stdout.String(), stderr.String())
	}

	// After a stop the next call starts anew.
	if next := scope.Progress("Again…"); next == progress {
		t.Errorf("a stopped line was reused")
	}
}
