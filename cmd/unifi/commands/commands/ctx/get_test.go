package ctx_test

import (
	"encoding/json"
	"testing"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	contextsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/contexts"
)

func TestGet(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout []string
		wantStderr []string
	}{
		{
			name:       "lists every context and marks the current one",
			args:       []string{"get"},
			wantStdout: []string{"NAME ACCOUNT TYPE CONTROLLER SITE", "cloud demo cloud udm-cloud Default", "→ home local local udm Default", "lake local local udm Lake House"},
		},
		{name: "ls is an alias", args: []string{"ls"}, wantStdout: []string{"→ home local local udm Default"}},
		{name: "the plural alias of the subject works", args: []string{"get", "lake"}, wantStdout: []string{"lake local local udm Lake House"}},
		{name: "an unknown context lists the known ones", args: []string{"get", "attic"}, wantCode: 1, wantStderr: []string{`Context "attic" does not exist.`, "Known contexts: cloud, home, lake."}},
		{name: "too many arguments", args: []string{"get", "a", "b"}, wantCode: 1, wantStderr: []string{"takes at most one argument: <context>"}},
		{name: "current prints only the name", args: []string{"current"}, wantStdout: []string{"home"}},
		{name: "wide shows where the controllers are", args: []string{"get", "--output", "wide"}, wantStdout: []string{"SITE ADDRESS OR CONSOLE", "cloud demo cloud udm-cloud Default demo-console-home", "→ home local local udm Default http://127.0.0.1:"}},
		{name: "an unknown verb suggests", args: []string{"gte"}, wantCode: 1, wantStderr: []string{`"gte" is not a command of`}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := run(t, clitest.New(t), tc.args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code %d, want %d; stderr:\n%s", result.Code, tc.wantCode, result.Stderr)
			}

			assertContains(t, result.Stdout, tc.wantStdout...)
			assertContains(t, result.Stderr, tc.wantStderr...)
		})
	}
}

func TestGetStructured(t *testing.T) {
	t.Parallel()

	result := run(t, clitest.New(t), "get", "--output", "json")
	if result.Code != 0 {
		t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
	}

	var entries []contextsview.Entry
	if decodeErr := json.Unmarshal([]byte(result.Stdout), &entries); decodeErr != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", decodeErr, result.Stdout)
	}

	want := []contextsview.Entry{
		{Name: "cloud", Account: "demo", Type: config.AccountCloud, Controller: "udm-cloud", Site: "Default"},
		{Name: "home", Current: true, Account: "local", Type: config.AccountLocal, Controller: "udm", Site: "Default"},
		{Name: "lake", Account: "local", Type: config.AccountLocal, Controller: "udm", Site: "Lake House"},
	}

	// Where the controllers are depends on the test server's port.
	for index := range entries {
		if entries[index].Target == "" {
			t.Errorf("entry %q has no target", entries[index].Name)
		}

		entries[index].Target = ""
	}

	if len(entries) != len(want) {
		t.Fatalf("got %d entries, want %d", len(entries), len(want))
	}

	for index, entry := range want {
		if entries[index] != entry {
			t.Errorf("entry %d = %+v, want %+v", index, entries[index], entry)
		}
	}
}

func TestCurrent(t *testing.T) {
	t.Parallel()

	t.Run("prints exactly the name", func(t *testing.T) {
		t.Parallel()

		result := run(t, clitest.New(t), "current")
		if result.Code != 0 || result.Stdout != "home\n" {
			t.Errorf("code %d stdout %q, want 0 and the bare name", result.Code, result.Stdout)
		}
	})

	t.Run("fails with advice when none is selected", func(t *testing.T) {
		t.Parallel()

		env := clitest.New(t)
		env.Config.File.CurrentContext = ""

		result := run(t, env, "current")
		if result.Code != 1 || result.Stdout != "" {
			t.Fatalf("code %d stdout %q, want 1 and nothing", result.Code, result.Stdout)
		}

		assertContains(t, result.Stderr, "No context is selected.", "unifi ctx use <name>", "unifi login")
	})

	t.Run("the bare subject shows help", func(t *testing.T) {
		t.Parallel()

		result := run(t, clitest.New(t))
		if result.Code != 0 {
			t.Fatalf("exit code %d", result.Code)
		}

		assertContains(t, result.Stdout, "List, switch and edit contexts", "describe", "rename")
	})
}
