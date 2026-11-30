package ctx_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller/cloud"
	contextsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/contexts"
)

func TestDescribe(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		prepare    func(env *clitest.Env)
		wantCode   int
		wantStdout []string
		wantAbsent []string
		wantStderr []string
	}{
		{
			name:       "the current context with a live check",
			args:       []string{"describe"},
			wantStdout: []string{"home ● current ● reachable", "Type local (API key of the controller, direct connection)", "API key stored in the memory credential store", "TLS verified with the system's certificate authorities", "UniFi Network", "Sites Default (default) Lake House"},
		},
		{
			name:       "a cloud context shows its console",
			args:       []string{"describe", "cloud"},
			wantStdout: []string{"cloud ● reachable", "E-mail " + cloud.DemoUsername, "Console ID " + cloud.ConsoleHomeID, "Cloud address http"},
			wantAbsent: []string{"● current"},
		},
		{
			name:       "--context selects like the argument",
			args:       []string{"describe", "--context", "lake"},
			wantStdout: []string{"lake ● reachable", "Default site Lake House", "Lake House (default)"},
		},
		{
			name:       "--offline skips the check",
			args:       []string{"describe", "--offline"},
			prepare:    func(env *clitest.Env) { env.Config.File.Controllers[0].Address = "http://127.0.0.1:1" },
			wantStdout: []string{"home ● current ○ not checked"},
			wantAbsent: []string{"Connectivity", "UniFi Network"},
		},
		{
			name:       "a rejected key is shown with advice and fails the health check",
			wantCode:   1,
			args:       []string{"describe"},
			prepare:    func(env *clitest.Env) { env.Credentials.Seed("local", credential.Secret{APIKey: "revoked"}) },
			wantStdout: []string{"home ● current ✗ unreachable", "The controller rejected the API key.", "Advice:", "unifi login"},
		},
		{
			name:       "a missing key is reported",
			args:       []string{"describe", "cloud", "--offline"},
			prepare:    func(env *clitest.Env) { _ = env.Credentials.Delete(context.Background(), "demo") },
			wantStdout: []string{"API key not stored: sign in again with `unifi login`"},
		},
		{name: "an unknown context", args: []string{"describe", "attic"}, wantCode: 1, wantStderr: []string{`Context "attic" does not exist.`}},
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

			assertContains(t, result.Stdout, tc.wantStdout...)
			assertContains(t, result.Stderr, tc.wantStderr...)

			for _, absent := range tc.wantAbsent {
				if strings.Contains(flat(result.Stdout), absent) {
					t.Errorf("output must not contain %q:\n%s", absent, result.Stdout)
				}
			}
		})
	}
}

func TestDescribeStructured(t *testing.T) {
	t.Parallel()

	result := run(t, clitest.New(t), "describe", "lake", "--output", "json")
	if result.Code != 0 {
		t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
	}

	var detail contextsview.Detail
	if decodeErr := json.Unmarshal([]byte(result.Stdout), &detail); decodeErr != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", decodeErr, result.Stdout)
	}

	if detail.Name != "lake" || detail.Current || detail.Site != "Lake House" || detail.CredentialStore != "memory" {
		t.Errorf("detail = %+v", detail)
	}

	if detail.Check == nil || !detail.Check.Reachable || detail.Check.Version == "" || len(detail.Check.Sites) != 2 {
		t.Errorf("check = %+v", detail.Check)
	}

	if strings.Contains(result.Stdout, "demo-api-key") {
		t.Errorf("the API key leaked into the output:\n%s", result.Stdout)
	}
}

func TestDescribeIsAHealthCheck(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{name: "an unreachable controller exits 1", args: []string{"describe", "down"}, wantCode: 1},
		{name: "structured output exits 1 too", args: []string{"describe", "down", "--output", "json"}, wantCode: 1},
		{name: "--offline does not check and exits 0", args: []string{"describe", "down", "--offline"}},
		{name: "a reachable controller exits 0", args: []string{"describe", "home"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			env.AddLocalContext("down", "http://127.0.0.1:1", "demo-api-key")

			result := run(t, env, tc.args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code %d, want %d; stderr:\n%s", result.Code, tc.wantCode, result.Stderr)
			}

			// The view carries the problem; nothing is reported a second time.
			if result.Stderr != "" || !strings.Contains(result.Stdout, "down") && !strings.Contains(result.Stdout, "home") {
				t.Errorf("stdout:\n%s\nstderr:\n%s", result.Stdout, result.Stderr)
			}

			if tc.wantCode == 1 && !strings.Contains(result.Stdout, "nreachable") && !strings.Contains(result.Stdout, `"reachable": false`) {
				t.Errorf("the failed check is not shown:\n%s", result.Stdout)
			}
		})
	}
}
