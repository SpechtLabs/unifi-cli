package commands_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// installation is a configuration on disk the way `unifi login` leaves it,
// in a private home directory. Nothing in it can be reached: the commands
// measured here must not need the network.
const installation = `apiVersion: unifi.specht-labs.de/v1alpha1
kind: Config
currentContext: home
accounts:
  - name: home
    type: local
controllers:
  - name: home
    address: http://127.0.0.1:1
contexts:
  - name: home
    account: home
    controller: home
    site: Default
`

// home writes the installation into a fresh home directory and returns the
// environment a process in it sees.
func home(tb testing.TB) (directory string, lookupEnv func(string) (string, bool)) {
	tb.Helper()

	directory = tb.TempDir()
	configFile := filepath.Join(directory, ".config", "unifi-cli", "config.yaml")

	if mkdirErr := os.MkdirAll(filepath.Dir(configFile), 0o700); mkdirErr != nil {
		tb.Fatalf("create the configuration directory: %v", mkdirErr)
	}

	if writeErr := os.WriteFile(configFile, []byte(installation), 0o600); writeErr != nil {
		tb.Fatalf("write the configuration: %v", writeErr)
	}

	environment := map[string]string{"UNIFI_CREDENTIAL_STORE": "file", "TERM": "xterm-256color"}

	return directory, func(key string) (string, bool) {
		value, set := environment[key]

		return value, set
	}
}

// execute runs `unifi <args>` the way main does, from wiring the
// application to closing it, and returns what it printed.
func execute(tb testing.TB, directory string, lookupEnv func(string) (string, bool), args ...string) string {
	tb.Helper()

	ctx := context.Background()

	application := app.New(app.WithHome(directory), app.WithEnvironment(lookupEnv))
	defer application.Close(ctx)

	var stdout, stderr bytes.Buffer

	root := commands.NewRoot(commands.WithApp(application))
	root.SetArgs(args)
	root.SetIn(strings.NewReader(""))
	root.SetOut(&stdout)
	root.SetErr(&stderr)

	if executeErr := root.ExecuteContext(ctx); executeErr != nil {
		tb.Fatalf("unifi %s: %v\n%s", strings.Join(args, " "), executeErr, stderr.String())
	}

	return stdout.String()
}

// startupCommands are the commands that must start instantly: they need
// neither the controller nor the keychain.
func startupCommands() map[string][]string {
	return map[string][]string{
		"version":             {"version"},
		"ctx get":             {"ctx", "get"},
		"prompt":              {"prompt"},
		"help":                {"clients", "--help"},
		"complete subcommand": {"__complete", "clients", ""},
		"complete context":    {"__complete", "ctx", "use", ""},
	}
}

func BenchmarkStartup(b *testing.B) {
	for name, args := range startupCommands() {
		b.Run(name, func(b *testing.B) {
			directory, lookupEnv := home(b)

			for b.Loop() {
				execute(b, directory, lookupEnv, args...)
			}
		})
	}
}

// TestStartupBudget keeps the commands that run on every prompt and every
// Tab press fast. The budgets are far above what the commands take (well
// under a millisecond to a few milliseconds in-process) and far below what a
// person notices, so that the test only fails for a real regression: a
// network call, a terminal query, a scan of a directory.
func TestStartupBudget(t *testing.T) {
	// Not parallel: the test measures wall-clock time.
	budgets := map[string]time.Duration{
		"version":             30 * time.Millisecond,
		"ctx get":             30 * time.Millisecond,
		"prompt":              10 * time.Millisecond,
		"help":                30 * time.Millisecond,
		"complete subcommand": 30 * time.Millisecond,
		"complete context":    30 * time.Millisecond,
	}

	const rounds = 20

	for name, args := range startupCommands() {
		t.Run(name, func(t *testing.T) {
			directory, lookupEnv := home(t)

			// The first run pays for one-time costs of the test binary.
			execute(t, directory, lookupEnv, args...)

			fastest := time.Hour

			for range rounds {
				started := time.Now()
				execute(t, directory, lookupEnv, args...)

				fastest = min(fastest, time.Since(started))
			}

			budget := budgets[name] * sharedRunnerSlack()

			if fastest > budget {
				t.Errorf("`unifi %s` takes %s at best, want at most %s", strings.Join(args, " "), fastest, budget)
			}
		})
	}
}

func TestPromptPrintsTheContextWithoutTouchingAnythingElse(t *testing.T) {
	t.Parallel()

	directory, lookupEnv := home(t)

	if got := execute(t, directory, lookupEnv, "prompt"); got != "home\n" {
		t.Errorf("prompt printed %q, want the context name", got)
	}

	// The prompt runs on every shell prompt: it must leave no trace beyond
	// what was there, in particular no cache and no credentials file.
	for _, unwanted := range []string{
		filepath.Join(directory, ".local", "state", "unifi-cli", "cache"),
		filepath.Join(directory, ".config", "unifi-cli", "credentials.yaml"),
	} {
		if _, statErr := os.Stat(unwanted); statErr == nil {
			t.Errorf("`unifi prompt` created %s", unwanted)
		}
	}
}

// Cobra completes file names for every command without a completion
// function. No command of unifi that takes no argument may do that.
func TestCommandsWithoutArgumentsCompleteNoFiles(t *testing.T) {
	t.Parallel()

	directory, lookupEnv := home(t)

	for _, args := range [][]string{
		{"version"}, {"dashboard"}, {"topology"}, {"shell"}, {"login"}, {"apply"}, {"diff"},
		{"ctx", "current"}, {"config", "view"}, {"config", "path"}, {"config", "edit"}, {"config", "init"},
		{"theme", "path"}, {"docs", "generate"}, {"clients"}, {"settings"},
	} {
		completed := execute(t, directory, lookupEnv, append(append([]string{"__complete"}, args...), "")...)

		// The last line is the directive: 4 is "no file completion".
		lines := strings.Split(strings.TrimSpace(completed), "\n")
		if directive := lines[len(lines)-1]; directive != ":4" {
			t.Errorf("`unifi %s <Tab>` ends in the directive %q, want :4 (no file completion)", strings.Join(args, " "), directive)
		}
	}
}

// pflag reads the first words in backticks in a flag's usage as the name of
// its value: "revoke the key `unifi login --sso` created" shows up in the
// help as "--revoke-key unifi login --sso". Backticks in a usage string are
// therefore only ever one deliberate placeholder, a single word such as
// `file` or `path=value`; commands and flags are named without them.
func TestFlagUsageNamesNoValueByAccident(t *testing.T) {
	t.Parallel()

	directory, lookupEnv := home(t)

	application := app.New(app.WithHome(directory), app.WithEnvironment(lookupEnv))
	defer application.Close(context.Background())

	root := commands.NewRoot(commands.WithApp(application))

	var walk func(cmd *cobra.Command)

	walk = func(cmd *cobra.Command) {
		cmd.Flags().VisitAll(func(flag *pflag.Flag) {
			name, _ := pflag.UnquoteUsage(flag)

			switch {
			case strings.Count(flag.Usage, "`") > 2:
				t.Errorf("`%s --%s`: the usage %q quotes more than its placeholder in backticks", cmd.CommandPath(), flag.Name, flag.Usage)
			case strings.ContainsAny(name, " -/"):
				t.Errorf("`%s --%s`: the help names the value %q; drop the backticks from %q", cmd.CommandPath(), flag.Name, name, flag.Usage)
			}
		})

		for _, child := range cmd.Commands() {
			walk(child)
		}
	}

	walk(root)
}

// sharedRunnerSlack widens the budgets on CI, where the race detector runs
// on shared machines that are several times slower than a developer's. The
// regressions the budgets exist for (a network call, a terminal query) cost
// far more than the widened budget.
func sharedRunnerSlack() time.Duration {
	if os.Getenv("CI") != "" {
		return 5
	}

	return 1
}
