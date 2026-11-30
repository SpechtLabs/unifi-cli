package consoles_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/consoles"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller/cloud"
)

func run(t *testing.T, env *clitest.Env, args ...string) clitest.Result {
	t.Helper()

	return env.RunCommands(t, func(application *app.App) []*cobra.Command {
		return []*cobra.Command{consoles.NewCommand(consoles.WithApp(application))}
	}, append([]string{"consoles"}, args...)...)
}

// flat joins wrapped output into one line.
func flat(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func TestConsoles(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		prepare    func(env *clitest.Env)
		wantCode   int
		wantStdout []string
		wantStderr []string
	}{
		{
			name:       "lists the consoles and marks the context's",
			args:       []string{"get", "--context", "cloud"},
			wantStdout: []string{"NAME MODEL VERSION STATUS IP ACCESS LAST SEEN", "→ Dream Machine Pro Max UDM Pro Max", "203.0.113.10 owner", "Lake House Gateway Cloud Gateway Ultra", "198.51.100.24 invited"},
		},
		{name: "wide adds the ID", args: []string{"ls", "--context", "cloud", "-o", "wide"}, wantStdout: []string{"LAST SEEN ID", cloud.ConsoleLakeID}},
		{name: "one console by name", args: []string{"get", "lake house gateway", "--context", "cloud"}, wantStdout: []string{"Lake House Gateway Cloud Gateway Ultra"}},
		{
			name:       "describe by ID",
			args:       []string{"describe", cloud.ConsoleHomeID, "--context", "cloud"},
			wantStdout: []string{"Dream Machine Pro Max ● online ● current context", "Model UDM Pro Max", "ID " + cloud.ConsoleHomeID, "WAN address 203.0.113.10", "Access owner"},
		},
		{
			name:       "a local account has no consoles and says what to do",
			args:       []string{"get"},
			wantCode:   1,
			wantStderr: []string{`The context "home" uses a local account`, "unifi login", "--context <name>", "unifi ctx describe"},
		},
		{name: "describe on a local account", args: []string{"describe", "x"}, wantCode: 1, wantStderr: []string{"uses a local account"}},
		{name: "an unknown console lists the available ones", args: []string{"describe", "attic", "--context", "cloud"}, wantCode: 1, wantStderr: []string{`The account has no console named "attic".`, "Available consoles: Dream Machine Pro Max, Lake House Gateway."}},
		{name: "describe needs a console", args: []string{"describe", "--context", "cloud"}, wantCode: 1, wantStderr: []string{"takes one argument: <console>"}},
		{
			name:       "a revoked key points at login",
			args:       []string{"get", "--context", "cloud"},
			prepare:    func(env *clitest.Env) { env.Credentials.Seed("demo", credential.Secret{APIKey: "revoked"}) },
			wantCode:   1,
			wantStderr: []string{`The consoles of the account "demo" could not be listed.`, "unifi login", "rejected the API key"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			if tc.prepare != nil {
				tc.prepare(env)
			}

			result := run(t, env, tc.args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code %d, want %d; stdout:\n%s\nstderr:\n%s", result.Code, tc.wantCode, result.Stdout, result.Stderr)
			}

			for _, want := range tc.wantStdout {
				if !strings.Contains(flat(result.Stdout), want) {
					t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
				}
			}

			for _, want := range tc.wantStderr {
				if !strings.Contains(flat(result.Stderr), want) {
					t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
				}
			}
		})
	}
}

func TestConsolesStructured(t *testing.T) {
	t.Parallel()

	result := run(t, clitest.New(t), "get", "--context", "cloud", "--output", "json")
	if result.Code != 0 {
		t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
	}

	var listed []api.Console
	if decodeErr := json.Unmarshal([]byte(result.Stdout), &listed); decodeErr != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", decodeErr, result.Stdout)
	}

	if len(listed) != 2 || listed[0].ID != cloud.ConsoleHomeID || !listed[0].Owner || listed[1].ID != cloud.ConsoleLakeID {
		t.Errorf("consoles = %+v", listed)
	}
}
