package logout_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/login"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/logout"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	supportmocks "github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support/mocks"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/client/sso"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller/cloud"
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

// The questions of a sign-out that revokes a key.
const (
	askSignOut = `Sign out of the context "sso"?`
	askRevoke  = `Also revoke the API key "unifi-cli (testbox)" at Ubiquiti?`
	askSignIn  = "Sign in to your UI account to revoke the key?"
)

// signedInWithSSO returns an environment with the context "sso", created by
// `unifi login --sso` against the mock cloud, so that the account records
// the key the sign-in created and the mock cloud knows that key.
func signedInWithSSO(t *testing.T) *clitest.Env {
	t.Helper()

	env := clitest.New(t)
	env.Stdin = cloud.DemoPassword

	result := env.RunCommands(t, func(application *app.App) []*cobra.Command {
		return []*cobra.Command{login.NewCommand(login.WithApp(application), login.WithHostname(func() (string, error) { return "testbox", nil }))}
	}, "login", "--sso", "--username", cloud.DemoUsername, "--password-stdin", "--one-time-code", cloud.DemoOneTimeCode,
		"--cloud-address", env.URL+"/cloud", "--console", "Dream Machine Pro Max", "--name", "sso", "--no-switch")
	if result.Code != 0 {
		t.Fatalf("sign in: exit code %d, stderr:\n%s", result.Code, result.Stderr)
	}

	env.Stdin = ""

	return env
}

// expireSession replaces the saved UI session with one the cloud refuses.
func expireSession(t *testing.T, env *clitest.Env) {
	t.Helper()

	secret, getErr := env.Credentials.Get(t.Context(), "sso")
	if getErr != nil {
		t.Fatalf("read the secret: %v", getErr)
	}

	secret.Cookie = "expired"
	env.Credentials.Seed("sso", secret)
}

// keyStillValid reports whether the key the sign-in created still exists at
// the mock cloud, by deleting it with a fresh session.
func keyStillValid(t *testing.T, env *clitest.Env) bool {
	t.Helper()

	application := env.App()
	defer application.Close(t.Context())

	client := application.SSO(app.Cloud{Address: env.URL + "/cloud"})

	session, loginErr := client.Login(t.Context(), sso.Credentials{Username: cloud.DemoUsername, Password: cloud.DemoPassword, OneTimeCode: cloud.DemoOneTimeCode})
	if loginErr != nil {
		t.Fatalf("sign in to check the key: %v", loginErr)
	}

	return client.DeleteAPIKey(t.Context(), session, "demo-key-1") == nil
}

func runWith(t *testing.T, env *clitest.Env, prompter support.Prompter, args ...string) clitest.Result {
	t.Helper()

	return env.RunCommands(t, func(application *app.App) []*cobra.Command {
		options := []logout.Option{logout.WithApp(application)}
		if prompter != nil {
			options = append(options, logout.WithPrompter(prompter))
		}

		return []*cobra.Command{logout.NewCommand(options...)}
	}, append([]string{"logout"}, args...)...)
}

func TestLogoutRevokesTheKeyOfASignIn(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args []string

		// expired makes the saved UI session invalid.
		expired bool

		// script answers the questions; nil means no terminal.
		script func(prompter *supportmocks.Prompter)

		wantCode   int
		wantValid  bool
		wantAsked  []string
		wantStdout []string
		wantStderr []string
	}{
		{
			name:       "without a terminal the key is kept and the user is told where to delete it",
			args:       []string{"sso", "--yes"},
			wantValid:  true,
			wantStdout: []string{`Signed out of the context "sso".`, `The API key "unifi-cli (testbox)" is still valid at Ubiquiti.`, "https://unifi.ui.com/settings/api-keys"},
		},
		{
			name:       "--revoke-key uses the saved session",
			args:       []string{"sso", "--yes", "--revoke-key"},
			wantStdout: []string{`Signed out of the context "sso".`, `Revoked the API key "unifi-cli (testbox)" at Ubiquiti.`},
		},
		{
			name:       "--keep-key keeps it",
			args:       []string{"sso", "--yes", "--keep-key"},
			wantValid:  true,
			wantStdout: []string{"is still valid at Ubiquiti"},
		},
		{
			name:       "--revoke-key with an expired session and no terminal signs out and then fails",
			args:       []string{"sso", "--yes", "--revoke-key"},
			expired:    true,
			wantCode:   1,
			wantValid:  true,
			wantStdout: []string{`Signed out of the context "sso".`, "is still valid at Ubiquiti"},
			wantStderr: []string{`The sign-out went through, but the API key "unifi-cli (testbox)" could not be revoked.`, "https://unifi.ui.com/settings/api-keys", "no terminal is attached"},
		},
		{
			name: "on a terminal the user is asked, and yes revokes",
			args: []string{"sso"},
			script: func(prompter *supportmocks.Prompter) {
				prompter.Confirmations[askSignOut] = true
				prompter.Confirmations[askRevoke] = true
			},
			wantAsked:  []string{askSignOut, askRevoke},
			wantStdout: []string{"Revoked the API key"},
		},
		{
			name: "on a terminal, no keeps the key",
			args: []string{"sso"},
			script: func(prompter *supportmocks.Prompter) {
				prompter.Confirmations[askSignOut] = true
				prompter.Confirmations[askRevoke] = false
			},
			wantValid:  true,
			wantAsked:  []string{askSignOut, askRevoke},
			wantStdout: []string{"is still valid at Ubiquiti"},
		},
		{
			name: "--yes on a terminal asks nothing and keeps the key",
			args: []string{"sso", "--yes"},
			script: func(*supportmocks.Prompter) {
			},
			wantValid:  true,
			wantAsked:  []string{},
			wantStdout: []string{"is still valid at Ubiquiti"},
		},
		{
			name:    "an expired session means signing in again, with a retried one-time code",
			args:    []string{"sso"},
			expired: true,
			script: func(prompter *supportmocks.Prompter) {
				prompter.Confirmations[askSignOut] = true
				prompter.Confirmations[askRevoke] = true
				prompter.Confirmations[askSignIn] = true
				prompter.Inputs[support.QuestionPass] = []string{cloud.DemoPassword}
				prompter.Inputs[support.QuestionOneTimeCode] = []string{"000000", cloud.DemoOneTimeCode}
			},
			wantAsked:  []string{askSignOut, askRevoke, askSignIn, support.QuestionPass, support.QuestionOneTimeCode, support.QuestionOneTimeCode},
			wantStdout: []string{"Revoked the API key"},
			wantStderr: []string{"The one-time code was not accepted."},
		},
		{
			name:    "declining to sign in again keeps the key",
			args:    []string{"sso"},
			expired: true,
			script: func(prompter *supportmocks.Prompter) {
				prompter.Confirmations[askSignOut] = true
				prompter.Confirmations[askRevoke] = true
				prompter.Confirmations[askSignIn] = false
			},
			wantValid:  true,
			wantAsked:  []string{askSignOut, askRevoke, askSignIn},
			wantStdout: []string{"is still valid at Ubiquiti", "https://unifi.ui.com/settings/api-keys"},
		},
		{
			name:    "a wrong password keeps the key and says why",
			args:    []string{"sso"},
			expired: true,
			script: func(prompter *supportmocks.Prompter) {
				prompter.Confirmations[askSignOut] = true
				prompter.Confirmations[askRevoke] = true
				prompter.Confirmations[askSignIn] = true
				prompter.Inputs[support.QuestionPass] = []string{"wrong"}
			},
			wantValid:  true,
			wantStdout: []string{`Signed out of the context "sso".`, "is still valid at Ubiquiti"},
			wantStderr: []string{"rejected the e-mail address or the password"},
		},
		{
			name: "declining the sign-out changes nothing",
			args: []string{"sso"},
			script: func(prompter *supportmocks.Prompter) {
				prompter.Confirmations[askSignOut] = false
			},
			wantCode:   1,
			wantValid:  true,
			wantAsked:  []string{askSignOut},
			wantStderr: []string{"The sign-out was not confirmed"},
		},
		{
			name:       "the two flags contradict each other",
			args:       []string{"sso", "--yes", "--revoke-key", "--keep-key"},
			wantCode:   1,
			wantValid:  true,
			wantStderr: []string{"cannot be used together"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := signedInWithSSO(t)
			if tc.expired {
				expireSession(t, env)
			}

			var prompter *supportmocks.Prompter

			result := clitest.Result{}

			if tc.script != nil {
				prompter = supportmocks.NewPrompter()
				tc.script(prompter)
				result = runWith(t, env, prompter, tc.args...)
			} else {
				result = runWith(t, env, nil, tc.args...)
			}

			if result.Code != tc.wantCode {
				t.Fatalf("exit code %d, want %d; stdout:\n%s\nstderr:\n%s", result.Code, tc.wantCode, result.Stdout, result.Stderr)
			}

			if tc.wantAsked != nil && strings.Join(prompter.Asked, "|") != strings.Join(tc.wantAsked, "|") {
				t.Errorf("asked %q, want %q", prompter.Asked, tc.wantAsked)
			}

			flatOut := strings.Join(strings.Fields(result.Stdout), " ")
			for _, want := range tc.wantStdout {
				if !strings.Contains(flatOut, want) {
					t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
				}
			}

			flatErr := strings.Join(strings.Fields(result.Stderr), " ")
			for _, want := range tc.wantStderr {
				if !strings.Contains(flatErr, want) {
					t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
				}
			}

			for _, secret := range []string{cloud.DefaultAPIKey, cloud.SessionToken(cloud.DefaultAPIKey), cloud.DemoPassword} {
				if strings.Contains(result.Stdout+result.Stderr, secret) {
					t.Errorf("a secret was printed:\n%s\n%s", result.Stdout, result.Stderr)
				}
			}

			if got := keyStillValid(t, env); got != tc.wantValid {
				t.Errorf("key still valid at the cloud = %t, want %t", got, tc.wantValid)
			}
		})
	}
}

func TestLogoutLeavesOtherKeysAlone(t *testing.T) {
	t.Parallel()

	t.Run("an account another context still uses keeps its key without a question", func(t *testing.T) {
		t.Parallel()

		env := signedInWithSSO(t)
		env.Config.File.SetContext(appconfig.Context{Name: "sso-lake", Account: "sso", Controller: "sso", Site: "Lake House"})

		prompter := supportmocks.NewPrompter()
		prompter.Confirmations[askSignOut] = true

		result := runWith(t, env, prompter, "sso")
		if result.Code != 0 || strings.Contains(result.Stdout, "Ubiquiti") || len(prompter.Asked) != 1 {
			t.Errorf("code %d, asked %q, stdout:\n%s", result.Code, prompter.Asked, result.Stdout)
		}

		if !keyStillValid(t, env) {
			t.Errorf("the key of an account still in use was revoked")
		}
	})

	t.Run("a key the user brought is never offered for revocation", func(t *testing.T) {
		t.Parallel()

		prompter := supportmocks.NewPrompter()
		prompter.Confirmations[`Sign out of the context "cloud"?`] = true

		result := runWith(t, clitest.New(t), prompter, "cloud", "--revoke-key")
		if result.Code != 0 || strings.Contains(result.Stdout, "Ubiquiti") || len(prompter.Asked) != 1 {
			t.Errorf("code %d, asked %q, stdout:\n%s", result.Code, prompter.Asked, result.Stdout)
		}
	})

	t.Run("structured output lists what became of the keys", func(t *testing.T) {
		t.Parallel()

		result := runWith(t, signedInWithSSO(t), nil, "sso", "--yes", "--revoke-key", "--output", "json")
		if result.Code != 0 {
			t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
		}

		var got logout.Result
		if decodeErr := json.Unmarshal([]byte(result.Stdout), &got); decodeErr != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", decodeErr, result.Stdout)
		}

		if strings.Join(got.Contexts, ",") != "sso" || strings.Join(got.RevokedKeys, ",") != "unifi-cli (testbox)" || len(got.KeptKeys) != 0 || got.CurrentContext != "home" {
			t.Errorf("result = %+v", got)
		}
	})
}

func TestLogoutTellsAnOutageFromAnExpiredSession(t *testing.T) {
	t.Parallel()

	// unreachable points the account's cloud at a port nothing listens on.
	unreachable := func(t *testing.T, env *clitest.Env) {
		t.Helper()

		controller, _ := env.Config.File.Controller("sso")
		controller.CloudAddress = "http://127.0.0.1:1"
		env.Config.File.SetController(controller)
	}

	t.Run("an account service that cannot be reached is not called an expired session", func(t *testing.T) {
		t.Parallel()

		env := signedInWithSSO(t)
		unreachable(t, env)

		result := runWith(t, env, nil, "sso", "--yes", "--revoke-key")
		if result.Code != 1 {
			t.Fatalf("exit code %d, want 1", result.Code)
		}

		flat := strings.Join(strings.Fields(result.Stderr), " ")
		if strings.Contains(flat, "expired") || !strings.Contains(flat, "could not be reached") || !strings.Contains(flat, "https://unifi.ui.com/settings/api-keys") {
			t.Errorf("stderr:\n%s", result.Stderr)
		}
	})

	t.Run("on a terminal an outage does not ask to sign in again", func(t *testing.T) {
		t.Parallel()

		env := signedInWithSSO(t)
		unreachable(t, env)

		prompter := supportmocks.NewPrompter()
		prompter.Confirmations[askSignOut] = true
		prompter.Confirmations[askRevoke] = true

		result := runWith(t, env, prompter, "sso")
		if result.Code != 0 || strings.Join(prompter.Asked, "|") != askSignOut+"|"+askRevoke {
			t.Fatalf("code %d, asked %q", result.Code, prompter.Asked)
		}

		flat := strings.Join(strings.Fields(result.Stdout+result.Stderr), " ")
		if strings.Contains(flat, "expired") || !strings.Contains(flat, "could not be reached") || !strings.Contains(flat, "is still valid at Ubiquiti") {
			t.Errorf("output:\n%s\n%s", result.Stdout, result.Stderr)
		}
	})

	t.Run("an expired session is called that, and asks to sign in", func(t *testing.T) {
		t.Parallel()

		env := signedInWithSSO(t)
		expireSession(t, env)

		result := runWith(t, env, nil, "sso", "--yes", "--revoke-key")

		flat := strings.Join(strings.Fields(result.Stderr), " ")
		if result.Code != 1 || !strings.Contains(flat, "The UI session saved at sign-in has expired.") {
			t.Errorf("code %d, stderr:\n%s", result.Code, result.Stderr)
		}
	})

	t.Run("no saved session is called that", func(t *testing.T) {
		t.Parallel()

		env := signedInWithSSO(t)

		secret, _ := env.Credentials.Get(t.Context(), "sso")
		secret.Cookie = ""
		env.Credentials.Seed("sso", secret)

		result := runWith(t, env, nil, "sso", "--yes", "--revoke-key")

		flat := strings.Join(strings.Fields(result.Stderr), " ")
		if result.Code != 1 || !strings.Contains(flat, "No UI session was saved at sign-in.") || strings.Contains(flat, "expired") {
			t.Errorf("code %d, stderr:\n%s", result.Code, result.Stderr)
		}
	})

	t.Run("a key that is already gone at Ubiquiti counts as revoked", func(t *testing.T) {
		t.Parallel()

		env := signedInWithSSO(t)
		if !keyStillValid(t, env) {
			t.Fatalf("the key was not there to begin with")
		}

		// keyStillValid deleted it: the service now answers "not found".
		result := runWith(t, env, nil, "sso", "--yes", "--revoke-key")
		if result.Code != 0 || !strings.Contains(result.Stdout, "Revoked the API key") {
			t.Errorf("code %d, stdout:\n%s\nstderr:\n%s", result.Code, result.Stdout, result.Stderr)
		}
	})
}

func TestLogoutAllCarriesOnPastAKeyThatCannotBeDeleted(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	env.Credentials.DeleteFunc = func(_ context.Context, account string) humane.Error {
		if account == "local" {
			return humane.New("The keychain refused to delete the entry.", "Unlock the keychain.")
		}

		// The mock's own behavior for every other account.
		env.Credentials.Seed(account, credential.Secret{})

		return nil
	}

	result := run(t, env, "--all", "--yes")
	if result.Code != 1 {
		t.Fatalf("exit code %d, want 1; stdout:\n%s", result.Code, result.Stdout)
	}

	// The sign-out happened and is reported; the failure names what is left.
	file, _ := env.Config.Load(t.Context())
	if len(file.Contexts) != 0 || len(file.Accounts) != 0 {
		t.Errorf("the configuration still has %d contexts and %d accounts", len(file.Contexts), len(file.Accounts))
	}

	deleted := []string{}
	for _, call := range env.Credentials.Calls() {
		if call.Method == "Delete" {
			deleted = append(deleted, call.Account)
		}
	}

	if strings.Join(deleted, ",") != "demo,local" {
		t.Errorf("delete was attempted for %v, want every account despite the failure", deleted)
	}

	out := strings.Join(strings.Fields(result.Stdout), " ")
	for _, want := range []string{"Signed out of all 3 contexts.", `Removed the API key of the account "demo"`, `The API key of the account "local" is still in the credential store.`} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
		}
	}

	failure := strings.Join(strings.Fields(result.Stderr), " ")
	for _, want := range []string{`the API key of the account "local" could not be deleted`, "The contexts were removed", "keychain"} {
		if !strings.Contains(failure, want) {
			t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
		}
	}
}
