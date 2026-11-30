package logout_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/logout"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func run(t *testing.T, env *clitest.Env, args ...string) clitest.Result {
	t.Helper()

	return env.RunCommands(t, func(application *app.App) []*cobra.Command {
		return []*cobra.Command{logout.NewCommand(logout.WithApp(application))}
	}, append([]string{"logout"}, args...)...)
}

func TestLogout(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		args        []string
		noCurrent   bool
		wantCode    int
		wantNames   []string
		wantSecrets map[string]bool
		wantCurrent string
		wantStdout  []string
		wantStderr  []string
	}{
		{
			name:        "the current context by default; its shared account keeps its key",
			args:        []string{"--yes"},
			wantNames:   []string{"cloud", "lake"},
			wantSecrets: map[string]bool{"local": true, "demo": true},
			wantStdout:  []string{`Signed out of the context "home".`, "No context is selected now"},
		},
		{
			name:        "a named context takes its unshared account and key along",
			args:        []string{"cloud", "-y"},
			wantNames:   []string{"home", "lake"},
			wantSecrets: map[string]bool{"local": true, "demo": false},
			wantCurrent: "home",
			wantStdout:  []string{`Signed out of the context "cloud".`, `Removed the API key of the account "demo"`},
		},
		{
			name:        "--context selects like the argument",
			args:        []string{"--context", "lake", "--yes"},
			wantNames:   []string{"cloud", "home"},
			wantSecrets: map[string]bool{"local": true, "demo": true},
			wantCurrent: "home",
		},
		{
			name:        "--all removes every context and every key",
			args:        []string{"--all", "--yes"},
			wantNames:   []string{},
			wantSecrets: map[string]bool{"local": false, "demo": false},
			wantStdout:  []string{"Signed out of all 3 contexts.", "unifi login"},
		},
		{
			name:        "without --yes and without a terminal nothing happens",
			args:        []string{},
			wantCode:    1,
			wantNames:   []string{"cloud", "home", "lake"},
			wantSecrets: map[string]bool{"local": true, "demo": true},
			wantCurrent: "home",
			wantStderr:  []string{"needs confirmation", "--yes"},
		},
		{
			name:        "an unknown context",
			args:        []string{"attic", "--yes"},
			wantCode:    1,
			wantNames:   []string{"cloud", "home", "lake"},
			wantSecrets: map[string]bool{"local": true, "demo": true},
			wantCurrent: "home",
			wantStderr:  []string{`Context "attic" does not exist.`, "unifi ctx get"},
		},
		{
			name:        "--all with a name is contradictory",
			args:        []string{"lake", "--all", "--yes"},
			wantCode:    1,
			wantNames:   []string{"cloud", "home", "lake"},
			wantSecrets: map[string]bool{"local": true, "demo": true},
			wantCurrent: "home",
			wantStderr:  []string{"cannot be combined with a context name"},
		},
		{
			name:        "no current context and no name",
			args:        []string{"--yes"},
			noCurrent:   true,
			wantCode:    1,
			wantNames:   []string{"cloud", "home", "lake"},
			wantSecrets: map[string]bool{"local": true, "demo": true},
			wantStderr:  []string{"nothing to sign out of", "unifi logout <context>", "unifi logout --all"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			if tc.noCurrent {
				env.Config.File.CurrentContext = ""
			}

			result := run(t, env, tc.args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code %d, want %d; stderr:\n%s", result.Code, tc.wantCode, result.Stderr)
			}

			file, loadErr := env.Config.Load(t.Context())
			if loadErr != nil {
				t.Fatalf("load config: %v", loadErr)
			}

			if got := strings.Join(file.ContextNames(), ","); got != strings.Join(tc.wantNames, ",") {
				t.Errorf("contexts = %s, want %v", got, tc.wantNames)
			}

			if file.CurrentContext != tc.wantCurrent {
				t.Errorf("current context = %q, want %q", file.CurrentContext, tc.wantCurrent)
			}

			for account, want := range tc.wantSecrets {
				_, getErr := env.Credentials.Get(t.Context(), account)
				if got := getErr == nil; got != want {
					t.Errorf("secret of %q stored = %t, want %t", account, got, want)
				}
			}

			for _, want := range tc.wantStdout {
				if !strings.Contains(strings.Join(strings.Fields(result.Stdout), " "), want) {
					t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
				}
			}

			for _, want := range tc.wantStderr {
				if !strings.Contains(strings.Join(strings.Fields(result.Stderr), " "), want) {
					t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
				}
			}
		})
	}
}

func TestLogoutStructured(t *testing.T) {
	t.Parallel()

	result := run(t, clitest.New(t), "--all", "--yes", "--output", "json")
	if result.Code != 0 {
		t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
	}

	var removal support.Removal
	if decodeErr := json.Unmarshal([]byte(result.Stdout), &removal); decodeErr != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", decodeErr, result.Stdout)
	}

	if strings.Join(removal.Contexts, ",") != "cloud,home,lake" || strings.Join(removal.Accounts, ",") != "demo,local" || removal.CurrentContext != "" {
		t.Errorf("removal = %+v", removal)
	}
}

func TestLogoutAllWithoutContexts(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	env.Config.File.Contexts = nil
	env.Config.File.CurrentContext = ""

	result := run(t, env, "--all")
	if result.Code != 0 || !strings.Contains(result.Stdout, "There are no contexts to sign out of.") {
		t.Errorf("code %d, stdout:\n%s\nstderr:\n%s", result.Code, result.Stdout, result.Stderr)
	}
}
