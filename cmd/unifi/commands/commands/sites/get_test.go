package sites_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/sites"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	sitesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/sites"
)

func run(t *testing.T, env *clitest.Env, args ...string) clitest.Result {
	t.Helper()

	return env.RunCommands(t, func(application *app.App) []*cobra.Command {
		return []*cobra.Command{sites.NewCommand(sites.WithApp(application))}
	}, append([]string{"sites"}, args...)...)
}

// flat joins wrapped output into one line.
func flat(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func TestGet(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		prepare    func(env *clitest.Env)
		wantCode   int
		wantStdout []string
		wantStderr []string
	}{
		{name: "marks the context's default site", args: []string{"get"}, wantStdout: []string{"NAME REFERENCE ID", "→ Default default", "Lake House"}},
		{name: "another context marks its own site", args: []string{"ls", "--context", "lake"}, wantStdout: []string{"→ Lake House", "Default default"}},
		{name: "--site moves the mark", args: []string{"get", "--site", "Lake House"}, wantStdout: []string{"→ Lake House"}},
		{name: "through the cloud connector", args: []string{"get", "--context", "cloud"}, wantStdout: []string{"→ Default default"}},
		{name: "one site by reference", args: []string{"get", "default"}, wantStdout: []string{"→ Default default"}},
		{name: "an unknown site", args: []string{"get", "attic"}, wantCode: 1, wantStderr: []string{`The site "attic" does not exist on this controller.`, "Available sites: Default, Lake House."}},
		{name: "an unknown context", args: []string{"get", "--context", "attic"}, wantCode: 1, wantStderr: []string{`Context "attic" does not exist.`}},
		{
			name:       "a rejected key points at the context",
			args:       []string{"get"},
			prepare:    func(env *clitest.Env) { env.Credentials.Seed("local", credential.Secret{APIKey: "revoked"}) },
			wantCode:   1,
			wantStderr: []string{`The sites of the controller "udm" could not be listed.`, "unifi ctx describe", "rejected the API key"},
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
				t.Fatalf("exit code %d, want %d; stderr:\n%s", result.Code, tc.wantCode, result.Stderr)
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

func TestGetStructured(t *testing.T) {
	t.Parallel()

	result := run(t, clitest.New(t), "get", "--context", "lake", "--output", "json")
	if result.Code != 0 {
		t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
	}

	var entries []sitesview.Entry
	if decodeErr := json.Unmarshal([]byte(result.Stdout), &entries); decodeErr != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", decodeErr, result.Stdout)
	}

	if len(entries) != 2 || entries[0].Name != "Default" || entries[0].Current || entries[1].Name != "Lake House" || !entries[1].Current {
		t.Errorf("entries = %+v", entries)
	}

	if entries[0].ID == "" || entries[0].InternalReference != "default" {
		t.Errorf("first entry lacks its identifiers: %+v", entries[0])
	}
}
