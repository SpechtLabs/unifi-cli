package login_test

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/login"
	supportmocks "github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support/mocks"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller/cloud"
	loginview "github.com/spechtlabs/unifi-cli/pkg/tui/views/login"
)

const (
	consoleHome = "Dream Machine Pro Max"
	consoleLake = "Lake House Gateway"
)

// harness is one test's environment with what the command was given.
type harness struct {
	env      *clitest.Env
	prompter *supportmocks.Prompter
	opened   []string

	// hostname and hostnameErr are what the host name lookup answers.
	hostname    string
	hostnameErr error
}

// run executes `unifi login <args>`; the placeholder CLOUD in args is
// replaced with the mock cloud's address and LOCAL with the controller's.
func (harness *harness) run(t *testing.T, args ...string) clitest.Result {
	t.Helper()

	resolved := make([]string, 0, 1+len(args))
	resolved = append(resolved, "login")
	for _, arg := range args {
		arg = strings.ReplaceAll(arg, "CLOUD", harness.env.URL+"/cloud")
		resolved = append(resolved, strings.ReplaceAll(arg, "LOCAL", harness.env.URL))
	}

	return harness.env.RunCommands(t, func(application *app.App) []*cobra.Command {
		options := []login.Option{
			login.WithApp(application),
			login.WithHostname(func() (string, error) { return harness.hostname, harness.hostnameErr }),
			login.WithOpener(func(_ context.Context, url string) humane.Error {
				harness.opened = append(harness.opened, url)

				return nil
			}),
		}

		if harness.prompter != nil {
			options = append(options, login.WithPrompter(harness.prompter))
		}

		return []*cobra.Command{login.NewCommand(options...)}
	}, resolved...)
}

// file returns the stored configuration.
func (harness *harness) file(t *testing.T) config.File {
	t.Helper()

	file, loadErr := harness.env.Config.Load(t.Context())
	if loadErr != nil {
		t.Fatalf("load config: %v", loadErr)
	}

	return file
}

// key returns the API key stored for an account, "" when there is none.
func (harness *harness) key(t *testing.T, account string) string {
	t.Helper()

	secret, getErr := harness.env.Credentials.Get(t.Context(), account)
	if getErr != nil {
		return ""
	}

	return secret.APIKey
}

func newHarness(t *testing.T) *harness {
	t.Helper()

	return &harness{env: clitest.New(t), hostname: "testbox.example.net"}
}

func TestLoginNonInteractive(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		args        []string
		stdin       string
		environment map[string]string
		wantContext config.Context
		wantAccount config.Account

		// wantKeyExpiry is when the key the sign-in created expires, in
		// RFC 3339; empty for a key the user brought.
		wantKeyExpiry string
		wantControl   config.Controller
		wantCurrent   string
		wantOutput    []string
	}{
		{
			name:        "cloud key on stdin with console, site and name",
			args:        []string{"--api-key-stdin", "--cloud-address", "CLOUD", "--console", consoleHome, "--site", "Default", "--name", "work"},
			stdin:       cloud.DefaultAPIKey + "\n",
			wantContext: config.Context{Name: "work", Account: "work", Controller: "work", Site: "Default"},
			wantAccount: config.Account{Name: "work", Type: config.AccountCloud},
			wantControl: config.Controller{Name: "work", ConsoleID: cloud.ConsoleHomeID},
			wantCurrent: "work",
			wantOutput:  []string{`The context "work" is ready.`, consoleHome, "stored in the memory credential store", "unifi clients get"},
		},
		{
			name:        "cloud key from the environment, console by ID, name derived",
			args:        []string{"--cloud-address", "CLOUD", "--console", cloud.ConsoleLakeID, "--site", "lake house"},
			environment: map[string]string{"UNIFI_API_KEY": cloud.DefaultAPIKey},
			wantContext: config.Context{Name: "lake-house-gateway", Account: "lake-house-gateway", Controller: "lake-house-gateway", Site: "Lake House"},
			wantAccount: config.Account{Name: "lake-house-gateway", Type: config.AccountCloud},
			wantControl: config.Controller{Name: "lake-house-gateway", ConsoleID: cloud.ConsoleLakeID},
			wantCurrent: "lake-house-gateway",
		},
		{
			name:        "a cloud at an overridden address may skip TLS verification, and the controller remembers it",
			args:        []string{"--api-key", cloud.DefaultAPIKey, "--cloud-address", "CLOUD", "--insecure-skip-tls-verify", "--console", consoleHome, "--name", "selfsigned"},
			wantContext: config.Context{Name: "selfsigned", Account: "selfsigned", Controller: "selfsigned", Site: "Default"},
			wantAccount: config.Account{Name: "selfsigned", Type: config.AccountCloud},
			wantControl: config.Controller{Name: "selfsigned", ConsoleID: cloud.ConsoleHomeID, InsecureSkipTLSVerify: true},
			wantCurrent: "selfsigned",
		},
		{
			name:        "cloud key as flag keeps the current context with --no-switch",
			args:        []string{"--api-key", cloud.DefaultAPIKey, "--cloud-address", "CLOUD", "--console", consoleHome, "--no-switch"},
			wantContext: config.Context{Name: "dream-machine-pro-max", Account: "dream-machine-pro-max", Controller: "dream-machine-pro-max", Site: "Default"},
			wantAccount: config.Account{Name: "dream-machine-pro-max", Type: config.AccountCloud},
			wantControl: config.Controller{Name: "dream-machine-pro-max", ConsoleID: cloud.ConsoleHomeID},
			wantCurrent: clitest.ContextHome,
		},
		{
			name:        "local controller",
			args:        []string{"--local", "--address", "LOCAL", "--api-key-stdin", "--name", "lan", "--site", "Lake House"},
			stdin:       mockcontroller.DefaultAPIKey,
			wantContext: config.Context{Name: "lan", Account: "lan", Controller: "lan", Site: "Lake House"},
			wantAccount: config.Account{Name: "lan", Type: config.AccountLocal},
			wantControl: config.Controller{Name: "lan", Address: "LOCAL"},
			wantCurrent: "lan",
			wantOutput:  []string{"Controller", "(local)"},
		},
		{
			name:        "local controller named after its host",
			args:        []string{"--local", "--address", "LOCAL", "--api-key-stdin"},
			stdin:       mockcontroller.DefaultAPIKey,
			wantContext: config.Context{Name: "127.0.0.1", Account: "127.0.0.1", Controller: "127.0.0.1", Site: "Default"},
			wantAccount: config.Account{Name: "127.0.0.1", Type: config.AccountLocal},
			wantControl: config.Controller{Name: "127.0.0.1", Address: "LOCAL"},
			wantCurrent: "127.0.0.1",
		},
		{
			name:          "experimental sign-in with e-mail, password and one-time code",
			args:          []string{"--sso", "--username", cloud.DemoUsername, "--password-stdin", "--one-time-code", cloud.DemoOneTimeCode, "--cloud-address", "CLOUD", "--console", consoleHome, "--name", "sso"},
			stdin:         cloud.DemoPassword,
			wantContext:   config.Context{Name: "sso", Account: "sso", Controller: "sso", Site: "Default"},
			wantAccount:   config.Account{Name: "sso", Type: config.AccountCloud, Email: cloud.DemoUsername, KeyID: "demo-key-1", KeyName: "unifi-cli (testbox)", CreatedBySSO: true},
			wantKeyExpiry: "2027-03-14T20:30:00Z",
			wantControl:   config.Controller{Name: "sso", ConsoleID: cloud.ConsoleHomeID},
			wantCurrent:   "sso",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			harness := newHarness(t)
			harness.env.Stdin = tc.stdin

			maps.Copy(harness.env.Environment, tc.environment)

			result := harness.run(t, tc.args...)
			if result.Code != 0 {
				t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
			}

			file := harness.file(t)

			if got, _ := file.Context(tc.wantContext.Name); got != tc.wantContext {
				t.Errorf("context = %+v, want %+v", got, tc.wantContext)
			}

			gotAccount, _ := file.Account(tc.wantAccount.Name)

			gotExpiry := ""
			if gotAccount.KeyExpiresAt != nil {
				gotExpiry = gotAccount.KeyExpiresAt.Format(time.RFC3339)
				gotAccount.KeyExpiresAt = nil
			}

			if gotAccount != tc.wantAccount || gotExpiry != tc.wantKeyExpiry {
				t.Errorf("account = %+v expiring %q, want %+v expiring %q", gotAccount, gotExpiry, tc.wantAccount, tc.wantKeyExpiry)
			}

			wantController := tc.wantControl
			wantController.Address = strings.ReplaceAll(wantController.Address, "LOCAL", harness.env.URL)

			if wantController.ConsoleID != "" {
				wantController.CloudAddress = harness.env.URL + "/cloud"
			}

			if got, _ := file.Controller(wantController.Name); got != wantController {
				t.Errorf("controller = %+v, want %+v", got, wantController)
			}

			if file.CurrentContext != tc.wantCurrent {
				t.Errorf("current context = %q, want %q", file.CurrentContext, tc.wantCurrent)
			}

			if got := harness.key(t, tc.wantAccount.Name); got != cloud.DefaultAPIKey {
				t.Errorf("stored API key = %q, want the demo key", got)
			}

			for _, want := range tc.wantOutput {
				if !strings.Contains(result.Stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
				}
			}

			if strings.Contains(result.Stdout+result.Stderr, cloud.DefaultAPIKey) || strings.Contains(result.Stdout+result.Stderr, cloud.DemoPassword) {
				t.Errorf("a secret was echoed:\n%s\n%s", result.Stdout, result.Stderr)
			}

			// The contexts the environment started with are untouched.
			if _, kept := file.Context(clitest.ContextHome); !kept {
				t.Errorf("the existing context %q was lost", clitest.ContextHome)
			}
		})
	}
}

func TestLoginAllConsoles(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	harness.env.Environment["UNIFI_API_KEY"] = cloud.DefaultAPIKey

	result := harness.run(t, "--all-consoles", "--cloud-address", "CLOUD", "--output", "json")
	if result.Code != 0 {
		t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
	}

	var got loginview.Result
	if decodeErr := json.Unmarshal([]byte(result.Stdout), &got); decodeErr != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", decodeErr, result.Stdout)
	}

	want := loginview.Result{
		Mode: loginview.ModeCloud, Account: "ui", CredentialStore: "memory",
		Contexts: []loginview.Context{
			{Name: "dream-machine-pro-max", Account: "ui", Controller: "dream-machine-pro-max", Target: consoleHome, Site: "Default", Current: true},
			{Name: "lake-house-gateway", Account: "ui", Controller: "lake-house-gateway", Target: consoleLake, Site: "Default"},
		},
	}

	if len(got.Contexts) != len(want.Contexts) || got.Account != want.Account || got.CredentialStore != want.CredentialStore || got.Mode != want.Mode {
		t.Fatalf("result = %+v, want %+v", got, want)
	}

	for index, wantContext := range want.Contexts {
		if got.Contexts[index] != wantContext {
			t.Errorf("context %d = %+v, want %+v", index, got.Contexts[index], wantContext)
		}
	}

	if key := harness.key(t, "ui"); key != cloud.DefaultAPIKey {
		t.Errorf("stored API key = %q, want the demo key", key)
	}
}

func TestLoginNamesDoNotCollide(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	harness.env.Environment["UNIFI_API_KEY"] = cloud.DefaultAPIKey

	for _, wantName := range []string{"dream-machine-pro-max", "dream-machine-pro-max-2"} {
		result := harness.run(t, "--cloud-address", "CLOUD", "--console", consoleHome)
		if result.Code != 0 {
			t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
		}

		if current := harness.file(t).CurrentContext; current != wantName {
			t.Errorf("current context = %q, want %q", current, wantName)
		}
	}

	// Signing in again under an explicit name replaces that context and
	// leaves no stale account or key behind.
	result := harness.run(t, "--cloud-address", "CLOUD", "--console", consoleLake, "--name", "dream-machine-pro-max")
	if result.Code != 0 {
		t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
	}

	file := harness.file(t)

	controller, _ := file.Controller("dream-machine-pro-max")
	if controller.ConsoleID != cloud.ConsoleLakeID {
		t.Errorf("replaced context points at %q, want the lake console", controller.ConsoleID)
	}

	if len(file.Contexts) != 5 || len(file.Accounts) != 4 {
		t.Errorf("got %d contexts and %d accounts, want 5 and 4: %+v", len(file.Contexts), len(file.Accounts), file)
	}
}

func TestLoginFailures(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		args        []string
		stdin       string
		environment map[string]string
		wantStderr  []string
	}{
		{
			name:       "no key and no terminal names the flags",
			args:       []string{"--cloud-address", "CLOUD"},
			wantStderr: []string{"needs an API key", "--api-key-stdin", "UNIFI_API_KEY", "--api-key <key>"},
		},
		{
			name:        "several consoles and no terminal names the flags",
			args:        []string{"--cloud-address", "CLOUD"},
			environment: map[string]string{"UNIFI_API_KEY": cloud.DefaultAPIKey},
			wantStderr:  []string{"2 consoles", "--console <name>", "--all-consoles", consoleHome, consoleLake},
		},
		{
			name:        "unknown console lists the available ones",
			args:        []string{"--cloud-address", "CLOUD", "--console", "attic"},
			environment: map[string]string{"UNIFI_API_KEY": cloud.DefaultAPIKey},
			wantStderr:  []string{`no console named "attic"`, consoleHome},
		},
		{
			name:        "unknown site lists the available ones",
			args:        []string{"--cloud-address", "CLOUD", "--console", consoleHome, "--site", "attic"},
			environment: map[string]string{"UNIFI_API_KEY": cloud.DefaultAPIKey},
			wantStderr:  []string{`"attic" does not exist`, "Lake House"},
		},
		{
			name:       "rejected cloud key",
			args:       []string{"--cloud-address", "CLOUD", "--api-key-stdin"},
			stdin:      "wrong-key",
			wantStderr: []string{"could not be verified", "rejected the API key", "unifi login --local"},
		},
		{
			name:       "empty stdin",
			args:       []string{"--cloud-address", "CLOUD", "--api-key-stdin"},
			wantStderr: []string{"standard input is empty"},
		},
		{
			name:       "local without an address names the flag",
			args:       []string{"--local", "--api-key", mockcontroller.DefaultAPIKey},
			wantStderr: []string{"needs the controller's address", "--address <url>"},
		},
		{
			name:       "rejected local key",
			args:       []string{"--local", "--address", "LOCAL", "--api-key", "wrong-key"},
			wantStderr: []string{"sign-in to the controller", "rejected the API key"},
		},
		{
			name:       "address without --local",
			args:       []string{"--address", "LOCAL"},
			wantStderr: []string{"needs `--local`"},
		},
		{
			name:        "the real cloud is never reached without TLS verification",
			args:        []string{"--insecure-skip-tls-verify"},
			environment: map[string]string{"UNIFI_API_KEY": cloud.DefaultAPIKey},
			wantStderr:  []string{"`--insecure-skip-tls-verify`", "needs `--local`"},
		},
		{
			name:       "console with --local",
			args:       []string{"--local", "--address", "LOCAL", "--console", "x"},
			wantStderr: []string{"cannot be combined with `--local`"},
		},
		{
			name:       "sso without a password names the flag",
			args:       []string{"--sso", "--username", cloud.DemoUsername, "--cloud-address", "CLOUD"},
			wantStderr: []string{"needs the UI account's password", "--password-stdin"},
		},
		{
			name:       "sso without a one-time code names the flag",
			args:       []string{"--sso", "--username", cloud.DemoUsername, "--password-stdin", "--cloud-address", "CLOUD"},
			stdin:      cloud.DemoPassword,
			wantStderr: []string{"two-factor", "--one-time-code <code>"},
		},
		{
			name:       "sso with a wrong password",
			args:       []string{"--sso", "--username", cloud.DemoUsername, "--password-stdin", "--cloud-address", "CLOUD"},
			stdin:      "wrong",
			wantStderr: []string{"sign-in to the UI account failed"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			harness := newHarness(t)
			harness.env.Stdin = tc.stdin

			maps.Copy(harness.env.Environment, tc.environment)

			before := harness.file(t)

			result := harness.run(t, tc.args...)
			if result.Code != 1 {
				t.Fatalf("exit code %d, want 1; stdout:\n%s\nstderr:\n%s", result.Code, result.Stdout, result.Stderr)
			}

			flat := strings.Join(strings.Fields(result.Stderr), " ")
			for _, want := range tc.wantStderr {
				if !strings.Contains(flat, want) {
					t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
				}
			}

			after := harness.file(t)
			if len(after.Contexts) != len(before.Contexts) || after.CurrentContext != before.CurrentContext {
				t.Errorf("a failed sign-in changed the configuration: %+v", after)
			}

			if len(harness.env.Credentials.Calls()) != 0 && harness.key(t, "wrong") != "" {
				t.Errorf("a failed sign-in stored a secret")
			}
		})
	}
}

func TestLoginWizard(t *testing.T) {
	t.Parallel()

	t.Run("cloud: guide, browser, key, console and site", func(t *testing.T) {
		t.Parallel()

		harness := newHarness(t)
		harness.prompter = supportmocks.NewPrompter()
		harness.prompter.Confirmations["Open the API keys page in your browser?"] = true
		harness.prompter.Inputs["API key"] = []string{"mistyped", cloud.DefaultAPIKey}
		harness.prompter.Selections["Which console do you want to manage?"] = consoleLake
		harness.prompter.Selections["Which site should commands use by default?"] = "Lake House"

		result := harness.run(t, "--cloud-address", "CLOUD")
		if result.Code != 0 {
			t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
		}

		if len(harness.opened) != 1 || harness.opened[0] != loginview.CloudKeysURL {
			t.Errorf("opened %v, want the API keys page", harness.opened)
		}

		wantAsked := []string{
			"Open the API keys page in your browser?", "API key", "API key",
			"Which console do you want to manage?", "Which site should commands use by default?",
		}
		if strings.Join(harness.prompter.Asked, "|") != strings.Join(wantAsked, "|") {
			t.Errorf("asked %v, want %v", harness.prompter.Asked, wantAsked)
		}

		for _, want := range []string{"You need a Site Manager API key.", "did not accept this API key", "The API key works: it can see 2 consoles."} {
			if !strings.Contains(result.Stderr, want) {
				t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
			}
		}

		choices := harness.prompter.Requests[0].Choices
		if len(choices) != 3 || choices[2].Label != "All consoles" || choices[0].Detail != "UDM Pro Max · online" {
			t.Errorf("console choices = %+v", choices)
		}

		created, _ := harness.file(t).Context("lake-house-gateway")
		if created.Site != "Lake House" {
			t.Errorf("context = %+v, want site Lake House", created)
		}
	})

	t.Run("cloud: three rejected keys give up", func(t *testing.T) {
		t.Parallel()

		harness := newHarness(t)
		harness.prompter = supportmocks.NewPrompter()
		harness.prompter.Inputs["API key"] = []string{"wrong"}

		result := harness.run(t, "--cloud-address", "CLOUD", "--no-browser")
		if result.Code != 1 {
			t.Fatalf("exit code %d, want 1", result.Code)
		}

		if len(harness.prompter.Asked) != 3 {
			t.Errorf("asked %v, want the key three times", harness.prompter.Asked)
		}
	})

	t.Run("local: address and key", func(t *testing.T) {
		t.Parallel()

		harness := newHarness(t)
		harness.prompter = supportmocks.NewPrompter()
		harness.prompter.Inputs["Controller address"] = []string{harness.env.URL}
		harness.prompter.Inputs["API key"] = []string{mockcontroller.DefaultAPIKey}
		harness.prompter.Selections["Which site should commands use by default?"] = "Default"

		result := harness.run(t, "--local", "--name", "lan")
		if result.Code != 0 {
			t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
		}

		if !strings.Contains(result.Stderr, "You need an API key created on the console.") || !strings.Contains(result.Stderr, "The controller answers: UniFi Network") {
			t.Errorf("stderr lacks the guide or the progress:\n%s", result.Stderr)
		}

		if harness.key(t, "lan") != mockcontroller.DefaultAPIKey {
			t.Errorf("the key was not stored for the account lan")
		}
	})

	t.Run("sso: e-mail, password and a retried one-time code", func(t *testing.T) {
		t.Parallel()

		harness := newHarness(t)
		harness.prompter = supportmocks.NewPrompter()
		harness.prompter.Inputs["E-mail address of your UI account"] = []string{cloud.DemoUsername}
		harness.prompter.Inputs["Password"] = []string{cloud.DemoPassword}
		harness.prompter.Inputs["One-time code"] = []string{"000000", cloud.DemoOneTimeCode}

		result := harness.run(t, "--sso", "--cloud-address", "CLOUD", "--console", consoleHome, "--site", "Default", "--name", "sso")
		if result.Code != 0 {
			t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
		}

		for _, want := range []string{"experimental", "The one-time code was not accepted.", "Signed in as " + cloud.DemoUsername, `Created the Site Manager API key "unifi-cli (testbox)", valid until 14 March 2027`} {
			if !strings.Contains(result.Stderr, want) {
				t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
			}
		}

		account, _ := harness.file(t).Account("sso")
		if account.Email != cloud.DemoUsername || account.Type != config.AccountCloud {
			t.Errorf("account = %+v", account)
		}
	})
}

func TestLoginHelp(t *testing.T) {
	t.Parallel()

	result := newHarness(t).run(t, "--help")
	if result.Code != 0 {
		t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
	}

	for _, want := range []string{"EXPERIMENTAL", "--api-key-stdin", "--all-consoles", "-s, --site string", "Settings → API Keys", "unifi login --local --address"} {
		if !strings.Contains(result.Stdout, want) {
			t.Errorf("help lacks %q:\n%s", want, result.Stdout)
		}
	}

	if strings.Contains(result.Stdout, "--cloud-address") {
		t.Errorf("help shows the hidden --cloud-address flag:\n%s", result.Stdout)
	}
}

// cloudKeys lists the API keys of the demo account in the mock cloud, and
// creates count keys first, to bring the account closer to its limit.
func (harness *harness) cloudKeys(t *testing.T, create int) []map[string]any {
	t.Helper()

	call := func(method string, body string) map[string]any {
		request, _ := http.NewRequestWithContext(t.Context(), method, harness.env.URL+"/cloud/v1/keys", strings.NewReader(body))
		request.AddCookie(&http.Cookie{Name: cloud.SessionCookieName, Value: cloud.SessionToken(cloud.DefaultAPIKey)})

		response, callErr := http.DefaultClient.Do(request)
		if callErr != nil {
			t.Fatalf("%s keys: %v", method, callErr)
		}

		defer func() { _ = response.Body.Close() }()

		decoded := map[string]any{}
		_ = json.NewDecoder(response.Body).Decode(&decoded)

		return decoded
	}

	for range create {
		call(http.MethodPost, `{"name":"filler","expiration":"never","hostIds":["all"],"appScope":["network"]}`)
	}

	listed, _ := call(http.MethodGet, "")["data"].([]any)
	keys := make([]map[string]any, 0, len(listed))

	for _, entry := range listed {
		key, _ := entry.(map[string]any)
		keys = append(keys, key)
	}

	return keys
}

func TestLoginSSOCreatesKey(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		args        []string
		hostname    string
		hostnameErr error
		wantName    string
		wantExpiry  any
	}{
		{name: "three months, named after the machine", args: []string{"--key-expiration", "3m"}, hostname: "testbox.example.net", wantName: "unifi-cli (testbox)", wantExpiry: "2026-06-14T20:30:00Z"},
		{name: "one year by default", hostname: "laptop", wantName: "unifi-cli (laptop)", wantExpiry: "2027-03-14T20:30:00Z"},
		{name: "never, without a host name", args: []string{"--key-expiration", "never"}, hostnameErr: errors.New("no host name"), wantName: "unifi-cli", wantExpiry: nil},
		{name: "blank host name", hostname: "  ", wantName: "unifi-cli", wantExpiry: "2027-03-14T20:30:00Z"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			harness := newHarness(t)
			harness.hostname, harness.hostnameErr = tc.hostname, tc.hostnameErr
			harness.env.Stdin = cloud.DemoPassword

			args := append([]string{"--sso", "--username", cloud.DemoUsername, "--password-stdin", "--one-time-code", cloud.DemoOneTimeCode,
				"--cloud-address", "CLOUD", "--console", consoleHome, "--name", "sso"}, tc.args...)

			result := harness.run(t, args...)
			if result.Code != 0 {
				t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
			}

			keys := harness.cloudKeys(t, 0)
			if len(keys) != 1 {
				t.Fatalf("the mock cloud holds %d keys, want 1", len(keys))
			}

			if keys[0]["name"] != tc.wantName || keys[0]["expiresAt"] != tc.wantExpiry {
				t.Errorf("created key = name %v, expiresAt %v; want %q, %v", keys[0]["name"], keys[0]["expiresAt"], tc.wantName, tc.wantExpiry)
			}

			if got := harness.key(t, "sso"); got != cloud.DefaultAPIKey {
				t.Errorf("stored API key = %q, want the created key", got)
			}

			if strings.Contains(result.Stdout+result.Stderr, cloud.DefaultAPIKey) {
				t.Errorf("the created key was echoed:\n%s\n%s", result.Stdout, result.Stderr)
			}
		})
	}
}

func TestLoginSSOKeyFailures(t *testing.T) {
	t.Parallel()

	t.Run("unknown expiration is rejected before signing in", func(t *testing.T) {
		t.Parallel()

		harness := newHarness(t)
		harness.env.Stdin = cloud.DemoPassword

		result := harness.run(t, "--sso", "--username", cloud.DemoUsername, "--password-stdin", "--key-expiration", "2w", "--cloud-address", "CLOUD")
		flat := strings.Join(strings.Fields(result.Stderr), " ")

		if result.Code != 1 || !strings.Contains(flat, `"2w" is not a lifetime`) || !strings.Contains(flat, "1m, 3m, 6m, 1y, 3y, never") {
			t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
		}

		if len(harness.cloudKeys(t, 0)) != 0 {
			t.Errorf("a key was created")
		}
	})

	t.Run("key limit without a terminal explains the manual way", func(t *testing.T) {
		t.Parallel()

		harness := newHarness(t)
		harness.env.Stdin = cloud.DemoPassword
		harness.cloudKeys(t, cloud.DefaultMaxAPIKeys)

		result := harness.run(t, "--sso", "--username", cloud.DemoUsername, "--password-stdin", "--one-time-code", cloud.DemoOneTimeCode,
			"--cloud-address", "CLOUD", "--console", consoleHome, "--name", "sso")
		flat := strings.Join(strings.Fields(result.Stderr), " ")

		for _, want := range []string{"no API key could be created", "maximum number of API keys", "--api-key-stdin"} {
			if !strings.Contains(flat, want) {
				t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
			}
		}

		if result.Code != 1 || harness.key(t, "sso") != "" {
			t.Errorf("exit code %d, stored key %q", result.Code, harness.key(t, "sso"))
		}
	})

	t.Run("key limit in the wizard falls back to asking for a key", func(t *testing.T) {
		t.Parallel()

		harness := newHarness(t)
		harness.cloudKeys(t, cloud.DefaultMaxAPIKeys)
		harness.prompter = supportmocks.NewPrompter()
		harness.prompter.Inputs["E-mail address of your UI account"] = []string{cloud.DemoUsername}
		harness.prompter.Inputs["Password"] = []string{cloud.DemoPassword}
		harness.prompter.Inputs["One-time code"] = []string{cloud.DemoOneTimeCode}
		harness.prompter.Inputs["API key"] = []string{cloud.DefaultAPIKey}

		result := harness.run(t, "--sso", "--cloud-address", "CLOUD", "--console", consoleHome, "--site", "Default", "--name", "sso", "--no-browser")
		if result.Code != 0 {
			t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
		}

		flat := strings.Join(strings.Fields(result.Stderr), " ")
		for _, want := range []string{"maximum number of API keys", "You need a Site Manager API key."} {
			if !strings.Contains(flat, want) {
				t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
			}
		}

		if got := harness.key(t, "sso"); got != cloud.DefaultAPIKey {
			t.Errorf("stored API key = %q, want the typed key", got)
		}
	})
}

func TestLoginDoesNotAdviseToLogIn(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		args         []string
		wantHeadline string
		wantContext  string
	}{
		{name: "a rejected cloud key", args: []string{"--cloud-address", "CLOUD", "--api-key", "wrong-key"}, wantHeadline: "✗ The Site Manager API rejected the API key.", wantContext: "could not be verified"},
		{name: "a rejected local key", args: []string{"--local", "--address", "LOCAL", "--api-key", "wrong-key"}, wantHeadline: "API key", wantContext: "The sign-in to the controller at"},
		{name: "a controller that is not there", args: []string{"--local", "--address", "http://127.0.0.1:1", "--api-key", "any"}, wantHeadline: "127.0.0.1:1", wantContext: `The sign-in to the controller at "http://127.0.0.1:1" failed.`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := newHarness(t).run(t, tc.args...)
			if result.Code != 1 {
				t.Fatalf("exit code %d, want 1", result.Code)
			}

			flat := strings.Join(strings.Fields(result.Stderr), " ")
			for _, circular := range []string{"Run `unifi login` to", "Run `unifi login` again", "`unifi ctx get` to check"} {
				if strings.Contains(flat, circular) {
					t.Errorf("a failed sign-in advises %q:\n%s", circular, result.Stderr)
				}
			}

			// What went wrong leads, what was attempted follows, and there is
			// advice of the sign-in's own.
			if !strings.Contains(flat, "Advice:") || !strings.Contains(flat, tc.wantHeadline) || !strings.Contains(flat, tc.wantContext) {
				t.Errorf("want the headline %q, the context %q and advice:\n%s", tc.wantHeadline, tc.wantContext, result.Stderr)
			}
		})
	}
}

func TestLoginCertificateAuthority(t *testing.T) {
	t.Parallel()

	signed := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(signed.Close)

	caFile := filepath.Join(t.TempDir(), "cloud.pem")
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: signed.Certificate().Raw})

	if writeErr := os.WriteFile(caFile, certificate, 0o600); writeErr != nil {
		t.Fatalf("write the certificate: %v", writeErr)
	}

	t.Run("an overridden cloud may bring its certificate authority", func(t *testing.T) {
		t.Parallel()

		harness := newHarness(t)

		result := harness.run(t, "--api-key", cloud.DefaultAPIKey, "--cloud-address", "CLOUD", "--ca-file", caFile, "--console", consoleHome, "--name", "private")
		if result.Code != 0 {
			t.Fatalf("exit code %d, stderr:\n%s", result.Code, result.Stderr)
		}

		controller, _ := harness.file(t).Controller("private")
		if controller.CAFile != caFile || controller.InsecureSkipTLSVerify {
			t.Errorf("controller = %+v, want the certificate authority stored and verification on", controller)
		}
	})

	t.Run("the real cloud takes neither a certificate authority nor unverified TLS", func(t *testing.T) {
		t.Parallel()

		for _, flag := range [][]string{{"--ca-file", caFile}, {"--insecure-skip-tls-verify"}} {
			result := newHarness(t).run(t, append([]string{"--api-key", "any"}, flag...)...)
			if result.Code != 1 || !strings.Contains(result.Stderr, "needs `--local`") {
				t.Errorf("%v: exit code %d, stderr:\n%s", flag, result.Code, result.Stderr)
			}
		}
	})
}
