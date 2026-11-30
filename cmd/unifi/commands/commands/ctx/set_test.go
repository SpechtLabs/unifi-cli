package ctx_test

import (
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/pkg/config"
)

func TestSet(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		args        []string
		wantCode    int
		wantContext config.Context
		wantCurrent string
		wantStdout  []string
		wantStderr  []string
	}{
		{
			name:        "the site is checked and stored as the controller spells it",
			args:        []string{"set", "--site", "lake house"},
			wantContext: config.Context{Name: "home", Account: "local", Controller: "udm", Site: "Lake House"},
			wantCurrent: "home",
			wantStdout:  []string{`Updated the context "home".`},
		},
		{
			name:        "a site that does not exist is refused",
			args:        []string{"set", "home", "--site", "Attic"},
			wantCode:    1,
			wantContext: config.Context{Name: "home", Account: "local", Controller: "udm", Site: "Default"},
			wantCurrent: "home",
			wantStderr:  []string{`The site "Attic" does not exist on this controller.`, "Available sites: Default, Lake House."},
		},
		{
			name:        "--offline stores the site unchecked",
			args:        []string{"set", "home", "--site", "Attic", "--offline"},
			wantContext: config.Context{Name: "home", Account: "local", Controller: "udm", Site: "Attic"},
			wantCurrent: "home",
		},
		{
			name:        "an empty site clears the default",
			args:        []string{"set", "lake", "--site", ""},
			wantContext: config.Context{Name: "lake", Account: "local", Controller: "udm"},
			wantCurrent: "home",
		},
		{
			name:        "account and controller of another context",
			args:        []string{"set", "lake", "--account", "demo", "--controller", "udm-cloud"},
			wantContext: config.Context{Name: "lake", Account: "demo", Controller: "udm-cloud", Site: "Lake House"},
			wantCurrent: "home",
		},
		{
			name:        "--name renames and keeps the context current",
			args:        []string{"set", "--name", "house"},
			wantContext: config.Context{Name: "house", Account: "local", Controller: "udm", Site: "Default"},
			wantCurrent: "house",
			wantStdout:  []string{`Updated the context "house".`},
		},
		{
			name:        "--context selects the context to edit",
			args:        []string{"set", "--context", "cloud", "--site", "Lake House"},
			wantContext: config.Context{Name: "cloud", Account: "demo", Controller: "udm-cloud", Site: "Lake House"},
			wantCurrent: "home",
		},
		{
			name:        "an unknown account lists the known ones",
			args:        []string{"set", "--account", "nobody"},
			wantCode:    1,
			wantContext: config.Context{Name: "home", Account: "local", Controller: "udm", Site: "Default"},
			wantCurrent: "home",
			wantStderr:  []string{`The account "nobody" does not exist.`, "Known accounts: local, demo."},
		},
		{
			name:        "an unknown controller lists the known ones",
			args:        []string{"set", "--controller", "nothing"},
			wantCode:    1,
			wantContext: config.Context{Name: "home", Account: "local", Controller: "udm", Site: "Default"},
			wantCurrent: "home",
			wantStderr:  []string{`The controller "nothing" does not exist.`, "Known controllers: udm, udm-cloud."},
		},
		{
			name:        "a name that is taken is refused",
			args:        []string{"set", "--name", "lake"},
			wantCode:    1,
			wantContext: config.Context{Name: "home", Account: "local", Controller: "udm", Site: "Default"},
			wantCurrent: "home",
			wantStderr:  []string{`A context named "lake" already exists.`},
		},
		{
			name:        "nothing to change is a usage error",
			args:        []string{"set", "home"},
			wantCode:    1,
			wantContext: config.Context{Name: "home", Account: "local", Controller: "udm", Site: "Default"},
			wantCurrent: "home",
			wantStderr:  []string{"At least one of the flags `--site`, `--account`, `--controller` or `--name` is required."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)

			result := run(t, env, tc.args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code %d, want %d; stderr:\n%s", result.Code, tc.wantCode, result.Stderr)
			}

			file := stored(t, env)
			if got, _ := file.Context(tc.wantContext.Name); got != tc.wantContext {
				t.Errorf("context = %+v, want %+v", got, tc.wantContext)
			}

			if file.CurrentContext != tc.wantCurrent {
				t.Errorf("current context = %q, want %q", file.CurrentContext, tc.wantCurrent)
			}

			if len(file.Contexts) != 3 {
				t.Errorf("got %d contexts, want 3", len(file.Contexts))
			}

			assertContains(t, result.Stdout, tc.wantStdout...)
			assertContains(t, result.Stderr, tc.wantStderr...)
		})
	}
}

func TestRename(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		args        []string
		wantCode    int
		wantNames   []string
		wantCurrent string
		wantStderr  []string
	}{
		{name: "renames the current context", args: []string{"rename", "home", "house"}, wantNames: []string{"cloud", "house", "lake"}, wantCurrent: "house"},
		{name: "renames another context", args: []string{"rename", "lake", "cabin"}, wantNames: []string{"cabin", "cloud", "home"}, wantCurrent: "home"},
		{name: "a taken name is refused", args: []string{"rename", "lake", "home"}, wantCode: 1, wantNames: []string{"cloud", "home", "lake"}, wantCurrent: "home", wantStderr: []string{`A context named "home" already exists.`}},
		{name: "an unknown context", args: []string{"rename", "attic", "x"}, wantCode: 1, wantNames: []string{"cloud", "home", "lake"}, wantCurrent: "home", wantStderr: []string{`Context "attic" does not exist.`}},
		{name: "a name with a space", args: []string{"rename", "lake", "lake house"}, wantCode: 1, wantNames: []string{"cloud", "home", "lake"}, wantCurrent: "home", wantStderr: []string{"cannot be empty or contain spaces"}},
		{name: "one argument is not enough", args: []string{"rename", "lake"}, wantCode: 1, wantNames: []string{"cloud", "home", "lake"}, wantCurrent: "home", wantStderr: []string{"takes two arguments: <old> <new>"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)

			result := run(t, env, tc.args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code %d, want %d; stderr:\n%s", result.Code, tc.wantCode, result.Stderr)
			}

			file := stored(t, env)
			if got := strings.Join(file.ContextNames(), ","); got != strings.Join(tc.wantNames, ",") {
				t.Errorf("contexts = %s, want %v", got, tc.wantNames)
			}

			if file.CurrentContext != tc.wantCurrent {
				t.Errorf("current context = %q, want %q", file.CurrentContext, tc.wantCurrent)
			}

			assertContains(t, result.Stderr, tc.wantStderr...)
		})
	}
}
