package login_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"log/slog"
	"maps"
	"math/big"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/login"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	supportmocks "github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support/mocks"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/client/certpin"
	ssoclient "github.com/spechtlabs/unifi-cli/pkg/client/sso"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	clientmocks "github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	configmocks "github.com/spechtlabs/unifi-cli/pkg/config/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	credentialmocks "github.com/spechtlabs/unifi-cli/pkg/credential/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller/cloud"
)

// A failed sign-in under the name of an existing context must leave that
// context working: its key is only replaced once the new sign-in is saved.
func TestLoginUnderAnExistingNameIsAllOrNothing(t *testing.T) {
	t.Parallel()

	// signedIn returns a harness with a context "work" whose account "work"
	// holds a key and a session, as a previous sign-in left it.
	signedIn := func(t *testing.T) (*harness, credential.Secret) {
		t.Helper()

		harness := newHarness(t)
		harness.env.Environment["UNIFI_API_KEY"] = cloud.DefaultAPIKey

		if result := harness.run(t, "--cloud-address", "CLOUD", "--console", consoleHome, "--name", "work"); result.Code != 0 {
			t.Fatalf("first sign-in: %s", result.Stderr)
		}

		before := credential.Secret{APIKey: cloud.DefaultAPIKey, Cookie: "the session of the first sign-in"}
		harness.env.Credentials.Seed("work", before)

		return harness, before
	}

	cases := []struct {
		name       string
		breakIt    func(harness *harness)
		wantStderr []string
	}{
		{
			name: "the configuration cannot be saved",
			breakIt: func(harness *harness) {
				harness.env.Config.SaveError = humane.New("The disk is full.", "Free some space.")
			},
			wantStderr: []string{"The disk is full.", "could not be saved, so nothing was changed", "existing contexts and their keys are as they were"},
		},
		{
			name: "the key cannot be stored",
			breakIt: func(harness *harness) {
				harness.env.Credentials.SetFunc = func(context.Context, string, credential.Secret) humane.Error {
					return humane.New("The keychain is locked.", "Unlock it.")
				}
			},
			wantStderr: []string{"The keychain is locked.", "could not be stored, so nothing was changed"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			harness, before := signedIn(t)
			configBefore := harness.file(t)
			tc.breakIt(harness)

			result := harness.run(t, "--cloud-address", "CLOUD", "--console", consoleLake, "--name", "work")
			if result.Code != 1 {
				t.Fatalf("exit code %d, want 1; stdout:\n%s", result.Code, result.Stdout)
			}

			flat := strings.Join(strings.Fields(result.Stderr), " ")
			for _, want := range tc.wantStderr {
				if !strings.Contains(flat, want) {
					t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
				}
			}

			// The context still points at its console, and its key and
			// session are the ones from before.
			harness.env.Credentials.SetFunc = nil

			after := harness.file(t)
			controller, _ := after.Controller("work")
			old, _ := configBefore.Controller("work")

			if controller != old || len(after.Contexts) != len(configBefore.Contexts) {
				t.Errorf("the configuration changed: %+v", after)
			}

			if secret, getErr := harness.env.Credentials.Get(t.Context(), "work"); getErr != nil || secret != before {
				t.Errorf("the stored secret is %+v (%v), want the one from before", secret, getErr)
			}
		})
	}

	t.Run("a successful replacement deletes the old key last", func(t *testing.T) {
		t.Parallel()

		harness := newHarness(t)
		harness.env.Environment["UNIFI_API_KEY"] = cloud.DefaultAPIKey

		// The context "cloud" uses the account "demo" alone: replacing the
		// context makes that account's key a leftover.
		if result := harness.run(t, "--cloud-address", "CLOUD", "--console", consoleHome, "--name", clitest.ContextCloud); result.Code != 0 {
			t.Fatalf("sign-in: %s", result.Stderr)
		}

		order := []string{}
		for _, call := range harness.env.Credentials.Calls() {
			if call.Method != "Get" {
				order = append(order, call.Method+" "+call.Account)
			}
		}

		if strings.Join(order, ", ") != "Set cloud, Delete demo" {
			t.Errorf("credential store calls: %v, want the new key stored before the old one is deleted", order)
		}

		if _, gone := harness.env.Credentials.Get(t.Context(), "demo"); gone == nil {
			t.Errorf("the key of the replaced account is still stored")
		}
	})
}

func TestLoginCautionsAboutAKeyOnTheCommandLine(t *testing.T) {
	t.Parallel()

	const caution = "passed on the command line"

	t.Run("a person is told once, on stderr", func(t *testing.T) {
		t.Parallel()

		harness := newHarness(t)
		harness.prompter = supportmocks.NewPrompter()
		harness.prompter.Selections["Which site should commands use by default?"] = "Default"

		result := harness.run(t, "--api-key", cloud.DefaultAPIKey, "--cloud-address", "CLOUD", "--console", consoleHome)
		if result.Code != 0 {
			t.Fatalf("exit code %d: %s", result.Code, result.Stderr)
		}

		if strings.Count(result.Stderr, caution) != 1 || !strings.Contains(result.Stderr, "--api-key-stdin") || strings.Contains(result.Stdout, caution) {
			t.Errorf("want one caution on stderr that names --api-key-stdin:\n%s", result.Stderr)
		}
	})

	t.Run("a script is not", func(t *testing.T) {
		t.Parallel()

		result := newHarness(t).run(t, "--api-key", cloud.DefaultAPIKey, "--cloud-address", "CLOUD", "--console", consoleHome)
		if result.Code != 0 || strings.Contains(result.Stderr, caution) {
			t.Errorf("code %d, stderr:\n%s", result.Code, result.Stderr)
		}
	})

	t.Run("a key on stdin is not cautioned about", func(t *testing.T) {
		t.Parallel()

		harness := newHarness(t)
		harness.prompter = supportmocks.NewPrompter()
		harness.prompter.Selections["Which site should commands use by default?"] = "Default"
		harness.env.Stdin = cloud.DefaultAPIKey

		if result := harness.run(t, "--api-key-stdin", "--cloud-address", "CLOUD", "--console", consoleHome); strings.Contains(result.Stderr, caution) {
			t.Errorf("stderr:\n%s", result.Stderr)
		}
	})

	t.Run("the help says where the key shows", func(t *testing.T) {
		t.Parallel()

		help := newHarness(t).run(t, "--help").Stdout
		for _, want := range []string{"process list", "shell history", "--api-key-stdin", "UNIFI_API_KEY"} {
			if !strings.Contains(help, want) {
				t.Errorf("help lacks %q", want)
			}
		}
	})
}

// The key given with --api-key must not reach the application log, at any
// level, whether the sign-in works or fails.
func TestLoginKeepsTheKeyOutOfTheLog(t *testing.T) {
	t.Parallel()

	const key = "sk-live-0123456789-do-not-log"

	for _, site := range []string{"Default", "No Such Site"} {
		t.Run(site, func(t *testing.T) {
			t.Parallel()

			var log bytes.Buffer

			client := clientmocks.NewClient()
			application := app.New(
				app.WithPaths(config.Paths{ConfigDir: t.TempDir()}),
				app.WithEnvironment(func(string) (string, bool) { return "", false }),
				app.WithLogger(slog.New(slog.NewJSONHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug}))),
				app.WithConfigStore(configmocks.NewStore(config.Default())),
				app.WithCredentials(credentialmocks.NewStore("memory")),
				app.WithClientFactory(func(app.Connection) unifi.Client { return client }),
				app.WithDarkBackground(func() bool { return true }),
			)
			defer application.Close(context.Background())

			root := support.Structural(&cobra.Command{Use: "unifi", SilenceErrors: true, SilenceUsage: true})
			root.AddGroup(support.Groups()...)
			support.AddGlobalFlags(root)
			root.AddCommand(login.NewCommand(login.WithApp(application)))
			root.SetArgs([]string{"login", "--local", "--address", "http://unifi.test", "--api-key", key, "--site", site})
			root.SetIn(strings.NewReader(""))

			var stdout, stderr bytes.Buffer

			root.SetOut(&stdout)
			root.SetErr(&stderr)

			if executeErr := root.ExecuteContext(t.Context()); executeErr != nil {
				support.DisplayError(t.Context(), &stderr, application, root, executeErr)
			}

			for name, text := range map[string]string{"log": log.String(), "stdout": stdout.String(), "stderr": stderr.String()} {
				if strings.Contains(text, key) {
					t.Errorf("the key is in the %s:\n%s", name, text)
				}
			}

			if site != "Default" && !strings.Contains(log.String(), "command failed") {
				t.Errorf("the failure was not logged at all, so the test proves nothing:\n%s", log.String())
			}
		})
	}
}

func TestLoginStoresTheSessionOnlyWhenNeeded(t *testing.T) {
	t.Parallel()

	sso := []string{"--sso", "--username", cloud.DemoUsername, "--password-stdin", "--one-time-code", cloud.DemoOneTimeCode,
		"--cloud-address", "CLOUD", "--console", consoleHome, "--name", "sso"}

	cases := []struct {
		name        string
		args        []string
		stdin       string
		environment map[string]string
		wantSession bool
	}{
		{name: "a key the sign-in created keeps the session for revoking it", args: sso, stdin: cloud.DemoPassword, wantSession: true},
		{name: "--no-store-session keeps nothing", args: append(append([]string{}, sso...), "--no-store-session"), stdin: cloud.DemoPassword},
		{
			name: "a key the user brought has no session",
			args: []string{"--cloud-address", "CLOUD", "--console", consoleHome, "--name", "sso"}, environment: map[string]string{"UNIFI_API_KEY": cloud.DefaultAPIKey},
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
				t.Fatalf("exit code %d: %s", result.Code, result.Stderr)
			}

			secret, getErr := harness.env.Credentials.Get(t.Context(), "sso")
			if getErr != nil || (secret.Cookie != "") != tc.wantSession {
				t.Errorf("stored session %t (%v), want %t", secret.Cookie != "", getErr, tc.wantSession)
			}

			// The output says what was stored, and never shows it.
			leaked := secret.Cookie != "" && strings.Contains(result.Stdout+result.Stderr, secret.Cookie)
			if strings.Contains(result.Stdout, "UI session") != tc.wantSession || leaked {
				t.Errorf("stdout:\n%s", result.Stdout)
			}
		})
	}

	t.Run("the help says that the session is stored", func(t *testing.T) {
		t.Parallel()

		help := strings.Join(strings.Fields(newHarness(t).run(t, "--help").Stdout), " ")
		for _, want := range []string{"The password is never stored.", "The session of the sign-in is stored next to the key", "--no-store-session"} {
			if !strings.Contains(help, want) {
				t.Errorf("help lacks %q", want)
			}
		}
	})

	t.Run("--no-store-session needs --sso", func(t *testing.T) {
		t.Parallel()

		result := newHarness(t).run(t, "--no-store-session", "--api-key", "x")
		if result.Code != 1 || !strings.Contains(result.Stderr, "only applies to the experimental sign-in") {
			t.Errorf("code %d, stderr:\n%s", result.Code, result.Stderr)
		}
	})
}

// selfSigned creates a self-signed certificate for unifi.local and the
// given IP addresses.
func selfSigned(t *testing.T, addresses ...string) tls.Certificate {
	const commonName = "unifi.local"

	t.Helper()

	key, keyErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if keyErr != nil {
		t.Fatalf("generate a key: %v", keyErr)
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{commonName},
	}

	for _, address := range addresses {
		template.IPAddresses = append(template.IPAddresses, net.ParseIP(address))
	}

	raw, createErr := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if createErr != nil {
		t.Fatalf("create a certificate: %v", createErr)
	}

	return tls.Certificate{Certificate: [][]byte{raw}, PrivateKey: key}
}

// console serves the mock controller over TLS with a certificate.
func console(t *testing.T, env *clitest.Env, certificate tls.Certificate) *httptest.Server {
	t.Helper()

	server := httptest.NewUnstartedServer(env.Controller)
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{certificate}}
	server.Config.ErrorLog = nil
	server.StartTLS()
	t.Cleanup(server.Close)

	return server
}

// pinning is a harness whose sign-in goes to a console with a certificate
// of its own, and keeps pinned certificates in a temporary directory.
type pinning struct {
	env      *clitest.Env
	server   *httptest.Server
	certs    string
	prompter *supportmocks.Prompter
}

func newPinning(t *testing.T, certificate tls.Certificate) *pinning {
	t.Helper()

	env := clitest.New(t)

	return &pinning{env: env, server: console(t, env, certificate), certs: filepath.Join(t.TempDir(), "certs")}
}

func (pinning *pinning) run(t *testing.T, args ...string) clitest.Result {
	t.Helper()

	full := append([]string{"login", "--local", "--address", pinning.server.URL, "--api-key-stdin", "--name", "pinned"}, args...)
	pinning.env.Stdin = mockcontroller.DefaultAPIKey

	return pinning.env.RunCommands(t, func(application *app.App) []*cobra.Command {
		options := []login.Option{login.WithApp(application), login.WithCertificateDir(pinning.certs)}
		if pinning.prompter != nil {
			options = append(options, login.WithPrompter(pinning.prompter))
		}

		return []*cobra.Command{login.NewCommand(options...)}
	}, full...)
}

// leftovers lists what is in the certificate directory.
func (pinning *pinning) leftovers() []string {
	listed, _ := os.ReadDir(pinning.certs)

	names := make([]string, 0, len(listed))
	for _, file := range listed {
		names = append(names, file.Name())
	}

	return names
}

const askCertificate = "The controller's certificate is not trusted. What do you want to do?"

func TestLoginPinsAnUntrustedCertificate(t *testing.T) {
	t.Parallel()

	t.Run("--pin-certificate trusts exactly the presented certificate", func(t *testing.T) {
		t.Parallel()

		pinning := newPinning(t, selfSigned(t, "127.0.0.1"))

		result := pinning.run(t, "--pin-certificate")
		if result.Code != 0 {
			t.Fatalf("exit code %d: %s", result.Code, result.Stderr)
		}

		file, _ := pinning.env.Config.Load(t.Context())
		controller, _ := file.Controller("pinned")
		want := filepath.Join(pinning.certs, "pinned.pem")

		if controller.CAFile != want || controller.InsecureSkipTLSVerify {
			t.Fatalf("controller = %+v, want the pinned certificate %s and verification on", controller, want)
		}

		if info, statErr := os.Stat(want); statErr != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("the pinned certificate: %v", statErr)
		}

		if left := pinning.leftovers(); len(left) != 1 {
			t.Errorf("certificate directory: %v, want only the pinned certificate", left)
		}

		// A script gets the fingerprint to compare or record.
		if !strings.Contains(result.Stderr, "SHA-256 fingerprint: ") || !strings.Contains(result.Stderr, "unifi.local") {
			t.Errorf("stderr lacks the fingerprint:\n%s", result.Stderr)
		}

		// A later connection verifies against the pinned certificate.
		application := pinning.env.App()
		defer application.Close(context.Background())

		if _, sessionErr := application.Session(t.Context(), app.Selection{Context: "pinned"}); sessionErr != nil {
			t.Fatalf("a later connection with the pinned certificate failed: %v", sessionErr)
		}

		// A console that presents another certificate is refused, with
		// advice, instead of being trusted silently.
		impostor := console(t, pinning.env, selfSigned(t, "127.0.0.1"))
		controller.Address = impostor.URL
		pinning.env.Config.File.SetController(controller)

		changed := pinning.env.App()
		defer changed.Close(context.Background())

		_, changedErr := changed.Session(t.Context(), app.Selection{Context: "pinned"})
		if changedErr == nil {
			t.Fatalf("a changed certificate was accepted")
		}

		explained := support.Describe(changedErr)
		if !strings.Contains(explained.Message, "certificate") || len(explained.Advice) == 0 {
			t.Errorf("a changed certificate fails with %q and advice %q", explained.Message, explained.Advice)
		}

		// What the user is shown says that the pin no longer matches,
		// gives both fingerprints, and never suggests skipping verification.
		mismatch := support.PinMismatch(filepath.Dir(controller.CAFile), controller, changedErr)
		if mismatch == nil {
			t.Fatalf("a changed pinned certificate is not recognized as such: %v", changedErr)
		}

		shown := support.Describe(mismatch)
		text := shown.Message + "\n" + strings.Join(shown.Advice, "\n")

		pinnedPrint, _ := certpin.Load(controller.CAFile)
		presentedPrint := certpin.Choose([]*x509.Certificate{impostor.Certificate()}).Fingerprint

		for _, want := range []string{"is not trusted", "no longer matches the certificate pinned", "intercepting", "--pin-certificate", impostor.URL, pinnedPrint.Fingerprint, presentedPrint} {
			if !strings.Contains(text, want) {
				t.Errorf("the mismatch lacks %q:\n%s", want, text)
			}
		}

		if pinnedPrint.Fingerprint == presentedPrint || strings.Contains(strings.ToLower(text), "insecure") || strings.Contains(text, "caFile") {
			t.Errorf("the mismatch suggests weakening verification, or the fingerprints are the same:\n%s", text)
		}

		// A certificate the user supplied elsewhere, or another failure, is
		// not a pin mismatch.
		elsewhere := controller
		elsewhere.CAFile = filepath.Join(t.TempDir(), "own.pem")

		if support.PinMismatch(filepath.Dir(controller.CAFile), elsewhere, changedErr) != nil ||
			support.PinMismatch(filepath.Dir(controller.CAFile), controller, humane.New("The controller is down.", "Wait.")) != nil {
			t.Errorf("a failure that is no pin mismatch was explained as one")
		}
	})

	t.Run("without a terminal and without a flag the sign-in refuses and names the flags", func(t *testing.T) {
		t.Parallel()

		pinning := newPinning(t, selfSigned(t, "127.0.0.1"))

		result := pinning.run(t)
		if result.Code != 1 {
			t.Fatalf("exit code %d, want 1", result.Code)
		}

		flat := strings.Join(strings.Fields(result.Stderr), " ")
		for _, want := range []string{"is not trusted", "--pin-certificate", "--ca-file", "--insecure-skip-tls-verify"} {
			if !strings.Contains(flat, want) {
				t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
			}
		}

		// The failure is stated once, in the words of the user's address,
		// not once more with the path the client asked.
		if strings.Count(flat, "is not trusted") != 1 || strings.Contains(flat, "/proxy/network") {
			t.Errorf("the certificate failure is stated twice or with an internal path:\n%s", result.Stderr)
		}

		if file, _ := pinning.env.Config.Load(t.Context()); len(file.Contexts) != 3 || len(pinning.leftovers()) != 0 {
			t.Errorf("a refused sign-in left something behind: %v", pinning.leftovers())
		}
	})

	choices := []struct {
		name         string
		choice       string
		wantCode     int
		wantCAFile   bool
		wantInsecure bool
	}{
		{name: "the wizard pins by default", choice: "Pin this certificate", wantCAFile: true},
		{name: "the wizard can skip verification", choice: "Skip verification", wantInsecure: true},
		{name: "the wizard can abort", choice: "Abort", wantCode: 1},
	}

	for _, tc := range choices {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			pinning := newPinning(t, selfSigned(t, "127.0.0.1"))
			pinning.prompter = supportmocks.NewPrompter()
			pinning.prompter.Selections[askCertificate] = tc.choice
			pinning.prompter.Selections["Which site should commands use by default?"] = "Default"

			result := pinning.run(t)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code %d, want %d: %s", result.Code, tc.wantCode, result.Stderr)
			}

			// The question offers pinning first and shows the fingerprint.
			request := pinning.prompter.Requests[0]
			if request.Title != askCertificate || request.Choices[0].Label != "Pin this certificate" || request.Selected != 0 ||
				!strings.Contains(strings.Join(request.Description, "\n"), "SHA-256 fingerprint: ") {
				t.Errorf("the question: %+v", request)
			}

			file, _ := pinning.env.Config.Load(t.Context())
			controller, saved := file.Controller("pinned")

			if saved != (tc.wantCode == 0) || (controller.CAFile != "") != tc.wantCAFile || controller.InsecureSkipTLSVerify != tc.wantInsecure {
				t.Errorf("controller = %+v (saved %t)", controller, saved)
			}

			wantFiles := 0
			if tc.wantCAFile {
				wantFiles = 1
			}

			if left := pinning.leftovers(); len(left) != wantFiles {
				t.Errorf("certificate directory: %v, want %d files", left, wantFiles)
			}
		})
	}

	t.Run("a certificate that is not valid for the address cannot be pinned", func(t *testing.T) {
		t.Parallel()

		// A factory certificate names unifi.local; the address is an IP.
		pinning := newPinning(t, selfSigned(t))

		result := pinning.run(t, "--pin-certificate")
		if result.Code != 1 {
			t.Fatalf("exit code %d, want 1", result.Code)
		}

		flat := strings.Join(strings.Fields(result.Stderr), " ")
		for _, want := range []string{"cannot be pinned", "https://unifi.local", "--insecure-skip-tls-verify"} {
			if !strings.Contains(flat, want) {
				t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
			}
		}

		if left := pinning.leftovers(); len(left) != 0 {
			t.Errorf("a certificate that could not be pinned was left behind: %v", left)
		}
	})

	t.Run("a trusted controller needs no pin", func(t *testing.T) {
		t.Parallel()

		harness := newHarness(t)
		harness.env.Stdin = mockcontroller.DefaultAPIKey

		result := harness.run(t, "--local", "--address", "LOCAL", "--api-key-stdin", "--name", "plain", "--pin-certificate")
		if result.Code != 0 {
			t.Fatalf("exit code %d: %s", result.Code, result.Stderr)
		}

		if controller, _ := harness.file(t).Controller("plain"); controller.CAFile != "" || controller.InsecureSkipTLSVerify {
			t.Errorf("controller = %+v, want no TLS settings", controller)
		}
	})

	t.Run("--pin-certificate contradicts the other TLS flags and needs --local", func(t *testing.T) {
		t.Parallel()

		for _, args := range [][]string{
			{"--local", "--address", "LOCAL", "--api-key", "x", "--pin-certificate", "--insecure-skip-tls-verify"},
			{"--api-key", "x", "--pin-certificate"},
		} {
			if result := newHarness(t).run(t, args...); result.Code != 1 {
				t.Errorf("%v: exit code %d, want 1", args, result.Code)
			}
		}
	})
}

func TestLoginWithAnAddressAsArgument(t *testing.T) {
	t.Parallel()

	result := newHarness(t).run(t, "https://192.168.1.1")
	if result.Code != 1 {
		t.Fatalf("exit code %d, want 1", result.Code)
	}

	flat := strings.Join(strings.Fields(result.Stderr), " ")
	for _, want := range []string{`"https://192.168.1.1" is not understood`, "unifi login --local --address https://192.168.1.1", "without an address"} {
		if !strings.Contains(flat, want) {
			t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
		}
	}
}

func TestLoginNamesWhereTheKeyGoes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		store string
		want  string
	}{
		{name: "the credentials file when it was chosen", store: "file", want: "It is stored in the credentials file /config/credentials.yaml, never in the configuration file."},
		{name: "the keychain when it was chosen", store: "keyring", want: "It is stored in your OS keychain, never in the configuration file."},
		{name: "the keychain with its fallback otherwise", want: "your OS keychain (or, on a machine without one, the credentials file)"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			harness := newHarness(t)
			if tc.store != "" {
				harness.env.Environment["UNIFI_CREDENTIAL_STORE"] = tc.store
			}

			described := ""

			harness.prompter = supportmocks.NewPrompter()
			harness.prompter.InputFunc = func(_ context.Context, request support.InputRequest) (string, humane.Error) {
				described = strings.Join(request.Description, " ")

				return cloud.DefaultAPIKey, nil
			}
			harness.prompter.Selections["Which site should commands use by default?"] = "Default"

			if result := harness.run(t, "--cloud-address", "CLOUD", "--console", consoleHome, "--no-browser"); result.Code != 0 {
				t.Fatalf("exit code %d: %s", result.Code, result.Stderr)
			}

			if !strings.Contains(described, tc.want) {
				t.Errorf("the question says %q, want it to contain %q", described, tc.want)
			}
		})
	}
}

// keysOf lists the names of the API keys the demo UI account has.
func keysOf(t *testing.T, env *clitest.Env) []string {
	t.Helper()

	application := env.App()
	defer application.Close(context.Background())

	client := application.SSO(app.Cloud{Address: env.URL + "/cloud"})

	session, loginErr := client.Login(t.Context(), ssoclient.Credentials{Username: cloud.DemoUsername, Password: cloud.DemoPassword, OneTimeCode: cloud.DemoOneTimeCode})
	if loginErr != nil {
		t.Fatalf("sign in to list the keys: %v", loginErr)
	}

	keys, listErr := client.ListAPIKeys(t.Context(), session)
	if listErr != nil {
		t.Fatalf("list the keys: %v", listErr)
	}

	names := make([]string, 0, len(keys))
	for _, key := range keys {
		names = append(names, key.Name)
	}

	slices.Sort(names)

	return names
}

func TestLoginDoesNotPileUpKeysAndAccounts(t *testing.T) {
	t.Parallel()

	const (
		keyName    = "unifi-cli (testbox)"
		askReplace = `A key named "unifi-cli (testbox)" already exists (created 14 March 2026, never used). Replace it?`
	)

	signIn := func(t *testing.T, harness *harness, name string, extra ...string) clitest.Result {
		t.Helper()

		harness.env.Stdin = cloud.DemoPassword

		args := append([]string{"--sso", "--username", cloud.DemoUsername, "--password-stdin", "--one-time-code", cloud.DemoOneTimeCode,
			"--cloud-address", "CLOUD", "--console", consoleHome, "--site", "Default", "--name", name}, extra...)

		return harness.run(t, args...)
	}

	cases := []struct {
		name      string
		extra     []string
		answer    *bool
		wantKeys  []string
		wantKey   string
		wantAsked bool
	}{
		{name: "a script keeps the old key and numbers the new one", wantKeys: []string{keyName, keyName + " 2"}, wantKey: keyName + " 2"},
		{name: "--replace-key deletes the old key first", extra: []string{"--replace-key"}, wantKeys: []string{keyName}, wantKey: keyName},
		{name: "the wizard asks, and yes replaces", answer: new(true), wantKeys: []string{keyName}, wantKey: keyName, wantAsked: true},
		{name: "the wizard asks, and no numbers", answer: new(false), wantKeys: []string{keyName, keyName + " 2"}, wantKey: keyName + " 2", wantAsked: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			harness := newHarness(t)

			if first := signIn(t, harness, "first"); first.Code != 0 {
				t.Fatalf("first sign-in: %s", first.Stderr)
			}

			accountsBefore := len(harness.file(t).Accounts)

			if tc.answer != nil {
				harness.prompter = supportmocks.NewPrompter()
				harness.prompter.Confirmations[askReplace] = *tc.answer
			}

			second := signIn(t, harness, "second", tc.extra...)
			if second.Code != 0 {
				t.Fatalf("second sign-in: %s", second.Stderr)
			}

			if got := keysOf(t, harness.env); !slices.Equal(got, tc.wantKeys) {
				t.Errorf("the account has the keys %q, want %q", got, tc.wantKeys)
			}

			// Both contexts share the one account of the e-mail address, and
			// that account records the key that is stored now.
			file := harness.file(t)
			first, _ := file.Context("first")
			again, _ := file.Context("second")
			account, _ := file.Account(again.Account)

			if first.Account != again.Account || len(file.Accounts) != accountsBefore {
				t.Errorf("accounts: first uses %q, second uses %q, %d entries; want one shared account and %d entries", first.Account, again.Account, len(file.Accounts), accountsBefore)
			}

			if account.KeyName != tc.wantKey || account.KeyID == "" {
				t.Errorf("the account records the key %q (%s), want %q", account.KeyName, account.KeyID, tc.wantKey)
			}

			if asked := tc.answer != nil && slices.Contains(harness.prompter.Asked, askReplace); asked != tc.wantAsked {
				t.Errorf("asked to replace: %t, want %t", asked, tc.wantAsked)
			}
		})
	}

	t.Run("--replace-key needs --sso", func(t *testing.T) {
		t.Parallel()

		result := newHarness(t).run(t, "--replace-key", "--api-key", "x")
		if result.Code != 1 || !strings.Contains(result.Stderr, "only applies to the experimental sign-in") {
			t.Errorf("code %d, stderr:\n%s", result.Code, result.Stderr)
		}
	})
}

func TestLoginSaysOnceThatTheCodeWasRejected(t *testing.T) {
	t.Parallel()

	harness := newHarness(t)
	harness.env.Stdin = cloud.DemoPassword

	result := harness.run(t, "--sso", "--username", cloud.DemoUsername, "--password-stdin", "--one-time-code", "000000", "--cloud-address", "CLOUD")
	if result.Code != 1 {
		t.Fatalf("exit code %d, want 1", result.Code)
	}

	if strings.Count(result.Stderr, "not accept") != 1 || !strings.Contains(result.Stderr, "--one-time-code <code>") {
		t.Errorf("want the rejection said once, with how to pass the next code:\n%s", result.Stderr)
	}
}

func TestLoginAsksWhatToCallALocalController(t *testing.T) {
	t.Parallel()

	const askName = "Name of the context"

	t.Run("the wizard suggests the host and names everything after the answer", func(t *testing.T) {
		t.Parallel()

		harness := newHarness(t)
		harness.env.Stdin = mockcontroller.DefaultAPIKey
		harness.prompter = supportmocks.NewPrompter()
		harness.prompter.Selections["Which site should commands use by default?"] = "Default"

		suggested := ""
		harness.prompter.InputFunc = func(_ context.Context, request support.InputRequest) (string, humane.Error) {
			if request.Title != askName {
				return "", humane.New("An unexpected question: "+request.Title, "Fix the test.")
			}

			suggested = request.Initial

			for answer, problem := range map[string]bool{"my house": true, clitest.ContextHome: true, "house": false} {
				if got := request.Validate(answer) != ""; got != problem {
					return "", humane.New("The answer "+answer+" was judged wrongly.", "Fix the validation.")
				}
			}

			return "house", nil
		}

		result := harness.run(t, "--local", "--address", "LOCAL", "--api-key-stdin")
		if result.Code != 0 {
			t.Fatalf("exit code %d: %s", result.Code, result.Stderr)
		}

		created, _ := harness.file(t).Context("house")
		if suggested != "127.0.0.1" || created.Account != "house" || created.Controller != "house" {
			t.Errorf("suggested %q, created %+v; want the host suggested and everything named house", suggested, created)
		}
	})

	t.Run("--name answers the question", func(t *testing.T) {
		t.Parallel()

		harness := newHarness(t)
		harness.env.Stdin = mockcontroller.DefaultAPIKey
		harness.prompter = supportmocks.NewPrompter()
		harness.prompter.Selections["Which site should commands use by default?"] = "Default"

		result := harness.run(t, "--local", "--address", "LOCAL", "--api-key-stdin", "--name", "lan")
		if result.Code != 0 || slices.Contains(harness.prompter.Asked, askName) {
			t.Errorf("code %d, asked %q", result.Code, harness.prompter.Asked)
		}
	})
}
