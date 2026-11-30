package ctx_test

import (
	"strings"
	"testing"

	supportmocks "github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support/mocks"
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

func TestRenameTakesItsOwnEntriesAlong(t *testing.T) {
	t.Parallel()

	const ask = `Also rename the account and the controller "192.168.1.1" to "house"?`

	// lan adds a context the way `unifi login --local` names it: context,
	// account and controller all after the host.
	lan := func(t *testing.T) *clitest.Env {
		t.Helper()

		env := clitest.New(t)
		env.AddLocalContext("192.168.1.1", env.URL, "demo-api-key")

		return env
	}

	cases := []struct {
		name       string
		args       []string
		answer     *bool
		wantMoved  bool
		wantStdout string
	}{
		{name: "a script renames only the context", args: []string{"rename", "192.168.1.1", "house"}},
		{name: "--entries renames the account and the controller too", args: []string{"rename", "192.168.1.1", "house", "--entries"}, wantMoved: true, wantStdout: "its API key moved with it"},
		{name: "on a terminal yes renames them", args: []string{"rename", "192.168.1.1", "house"}, answer: new(true), wantMoved: true},
		{name: "on a terminal no keeps them", args: []string{"rename", "192.168.1.1", "house"}, answer: new(false)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := lan(t)

			var prompter *supportmocks.Prompter

			result := clitest.Result{}

			if tc.answer != nil {
				prompter = supportmocks.NewPrompter()
				prompter.Confirmations[ask] = *tc.answer
				result = runWith(t, env, prompter, tc.args...)
			} else {
				result = run(t, env, tc.args...)
			}

			if result.Code != 0 {
				t.Fatalf("exit code %d: %s", result.Code, result.Stderr)
			}

			wantEntry := "192.168.1.1"
			if tc.wantMoved {
				wantEntry = "house"
			}

			file := stored(t, env)
			renamed, _ := file.Context("house")
			_, hasAccount := file.Account(wantEntry)
			_, hasController := file.Controller(wantEntry)

			if renamed.Account != wantEntry || renamed.Controller != wantEntry || !hasAccount || !hasController {
				t.Errorf("context %+v, account %q present %t, controller present %t", renamed, wantEntry, hasAccount, hasController)
			}

			// The key is where the account is, and nowhere else.
			for account, want := range map[string]bool{"house": tc.wantMoved, "192.168.1.1": !tc.wantMoved} {
				_, getErr := env.Credentials.Get(t.Context(), account)
				if got := getErr == nil; got != want {
					t.Errorf("a key stored for %q: %t, want %t", account, got, want)
				}
			}

			assertContains(t, result.Stdout, `Renamed the context "192.168.1.1" to "house".`, tc.wantStdout)

			// The renamed context still reaches its controller.
			if check := run(t, env, "describe", "house"); check.Code != 0 {
				t.Errorf("the renamed context does not work:\n%s", check.Stdout)
			}
		})
	}

	t.Run("--entries says which entry another context still uses", func(t *testing.T) {
		t.Parallel()

		env := clitest.New(t)
		env.AddLocalContext("192.168.1.1", env.URL, "demo-api-key")

		file := env.Config.File
		file.SetContext(config.Context{Name: "attic", Account: "local", Controller: "192.168.1.1", Site: "Default"})
		env.Config.File = file

		result := run(t, env, "rename", "192.168.1.1", "house", "--entries")
		if result.Code != 0 {
			t.Fatalf("exit code %d: %s", result.Code, result.Stderr)
		}

		assertContains(t, result.Stdout,
			`Renamed the account "192.168.1.1" to "house" as well`,
			`The controller "192.168.1.1" keeps its name: the context "attic" uses it as well.`)
	})

	t.Run("entries another context uses are not offered", func(t *testing.T) {
		t.Parallel()

		env := clitest.New(t)
		prompter := supportmocks.NewPrompter()

		// home and lake share the account "local" and the controller "udm".
		result := runWith(t, env, prompter, "rename", "home", "house", "--entries")
		if result.Code != 0 || len(prompter.Asked) != 0 {
			t.Fatalf("code %d, asked %q: %s", result.Code, prompter.Asked, result.Stderr)
		}

		if renamed, _ := stored(t, env).Context("house"); renamed.Account != "local" || renamed.Controller != "udm" {
			t.Errorf("context = %+v, want its shared entries untouched", renamed)
		}

		// --entries that renames nothing says so, and why.
		assertContains(t, result.Stdout,
			`The account "local" keeps its name: it is not named after the context.`,
			`The controller "udm" keeps its name: it is not named after the context.`)
	})
}
