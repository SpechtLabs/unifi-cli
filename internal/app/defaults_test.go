package app_test

import (
	"context"
	"encoding/pem"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	configmocks "github.com/spechtlabs/unifi-cli/pkg/config/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	credentialmocks "github.com/spechtlabs/unifi-cli/pkg/credential/mocks"
)

func TestKeyringService(t *testing.T) {
	t.Parallel()

	defaultFile := filepath.Join(string(filepath.Separator), "home", "ada", ".config", "unifi-cli", "config.yaml")
	demoFile := filepath.Join(string(filepath.Separator), "tmp", "demo", "config.yaml")

	cases := []struct {
		name        string
		configFile  string
		defaultFile string
		want        string
	}{
		{name: "default location keeps the plain service", configFile: defaultFile, defaultFile: defaultFile, want: "unifi-cli"},
		{name: "default location spelled differently", configFile: filepath.Join(filepath.Dir(defaultFile), ".", "config.yaml"), defaultFile: defaultFile, want: "unifi-cli"},
		{name: "no configuration file", configFile: "", defaultFile: defaultFile, want: "unifi-cli"},
		{name: "another file gets its own service", configFile: demoFile, defaultFile: defaultFile, want: "unifi-cli:" + demoFile},
		{name: "another file spelled with a detour", configFile: filepath.Join(filepath.Dir(demoFile), "..", "demo", "config.yaml"), defaultFile: defaultFile, want: "unifi-cli:" + demoFile},
		{name: "a file next to the default one is still another file", configFile: filepath.Join(filepath.Dir(defaultFile), "work.yaml"), defaultFile: defaultFile, want: "unifi-cli:" + filepath.Join(filepath.Dir(defaultFile), "work.yaml")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := app.KeyringService(tc.configFile, tc.defaultFile); got != tc.want {
				t.Errorf("KeyringService(%q, %q) = %q, want %q", tc.configFile, tc.defaultFile, got, tc.want)
			}
		})
	}
}

func TestLogLevel(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		environ    map[string]string
		configured string
		wantBefore slog.Level
		wantAfter  slog.Level
	}{
		{name: "info until the configuration is loaded, then the configured level", configured: "debug", wantBefore: slog.LevelInfo, wantAfter: slog.LevelDebug},
		{name: "a quieter configured level", configured: "error", wantBefore: slog.LevelInfo, wantAfter: slog.LevelError},
		{name: "no configured level stays at info", configured: "", wantBefore: slog.LevelInfo, wantAfter: slog.LevelInfo},
		{name: "an unknown configured level stays at info", configured: "chatty", wantBefore: slog.LevelInfo, wantAfter: slog.LevelInfo},
		{name: "the environment wins over the configuration", environ: map[string]string{app.EnvLogLevel: "warn"}, configured: "debug", wantBefore: slog.LevelWarn, wantAfter: slog.LevelWarn},
		{name: "an unknown level in the environment is ignored", environ: map[string]string{app.EnvLogLevel: "chatty"}, configured: "debug", wantBefore: slog.LevelInfo, wantAfter: slog.LevelDebug},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			directory := t.TempDir()

			file := config.Default()
			file.Preferences.Log.Level = tc.configured

			application := app.New(
				app.WithPaths(config.Paths{
					ConfigFile: filepath.Join(directory, "config.yaml"),
					LogFile:    filepath.Join(directory, "unifi.log"),
				}),
				app.WithEnvironment(func(key string) (string, bool) {
					value, set := tc.environ[key]

					return value, set
				}),
				app.WithConfigStore(configmocks.NewStore(file)),
				app.WithCredentials(credentialmocks.NewStore("memory")),
			)
			defer application.Close(ctx)

			if got := lowestEnabled(ctx, application.Logger()); got != tc.wantBefore {
				t.Errorf("level before the configuration is loaded = %s, want %s", got, tc.wantBefore)
			}

			if _, loadErr := application.Config(ctx); loadErr != nil {
				t.Fatalf("Config: %v", loadErr)
			}

			if got := lowestEnabled(ctx, application.Logger()); got != tc.wantAfter {
				t.Errorf("level after the configuration is loaded = %s, want %s", got, tc.wantAfter)
			}
		})
	}
}

// lowestEnabled returns the lowest of the four standard levels a logger
// writes.
func lowestEnabled(ctx context.Context, logger *slog.Logger) slog.Level {
	for _, level := range []slog.Level{slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError} {
		if logger.Enabled(ctx, level) {
			return level
		}
	}

	return slog.LevelError + 1
}

func TestSiteManagerTLSVerification(t *testing.T) {
	t.Parallel()

	// A cloud with a self-signed certificate, like the mock's demo cloud.
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"data":[]}`))
	}))
	t.Cleanup(server.Close)

	caFile := filepath.Join(t.TempDir(), "cloud.pem")
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})

	if writeErr := os.WriteFile(caFile, certificate, 0o600); writeErr != nil {
		t.Fatalf("write the certificate: %v", writeErr)
	}

	cases := []struct {
		name    string
		cloud   app.Cloud
		wantErr bool
	}{
		{name: "an overridden cloud is verified by default", cloud: app.Cloud{Address: server.URL}, wantErr: true},
		{name: "an overridden cloud may skip verification", cloud: app.Cloud{Address: server.URL, InsecureSkipTLSVerify: true}},
		{name: "an overridden cloud is trusted through its certificate authority", cloud: app.Cloud{Address: server.URL, CAFile: caFile}},
		{name: "a certificate authority that cannot be read leaves the cloud untrusted", cloud: app.Cloud{Address: server.URL, CAFile: caFile + ".missing"}, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			directory := t.TempDir()

			application := app.New(
				app.WithPaths(config.Paths{
					ConfigFile: filepath.Join(directory, "config.yaml"),
					LogFile:    filepath.Join(directory, "unifi.log"),
				}),
				app.WithEnvironment(func(string) (string, bool) { return "", false }),
				app.WithConfigStore(configmocks.NewStore(config.Default())),
				app.WithCredentials(credentialmocks.NewStore("memory")),
			)
			defer application.Close(ctx)

			_, consolesErr := application.SiteManager("key", tc.cloud).Consoles(ctx)
			if (consolesErr != nil) != tc.wantErr {
				t.Errorf("Consoles error = %v, want an error: %t", consolesErr, tc.wantErr)
			}
		})
	}
}

func TestCloudOf(t *testing.T) {
	t.Parallel()

	controller := config.Controller{Name: "demo", ConsoleID: "console", CloudAddress: "https://localhost:8443/cloud", InsecureSkipTLSVerify: true, CAFile: "/etc/demo.pem"}

	want := app.Cloud{Address: "https://localhost:8443/cloud", InsecureSkipTLSVerify: true, CAFile: "/etc/demo.pem"}
	if got := app.CloudOf(controller); got != want {
		t.Errorf("CloudOf = %+v, want %+v", got, want)
	}
}

func TestCheckCredentialStore(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		backend    string
		wantErr    string
		wantAdvice string
	}{
		{name: "unset", backend: ""},
		{name: "auto", backend: app.CredentialStoreAuto},
		{name: "keyring", backend: app.CredentialStoreKeyring},
		{name: "file", backend: app.CredentialStoreFile},
		{name: "unknown", backend: "vault", wantErr: `UNIFI_CREDENTIAL_STORE is set to "vault", which is not a credential store.`, wantAdvice: "Use auto, keyring or file."},
		{name: "wrong case", backend: "File", wantErr: `UNIFI_CREDENTIAL_STORE is set to "File", which is not a credential store.`, wantAdvice: "Use auto, keyring or file."},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			checkErr := app.CheckCredentialStore(tc.backend)
			if tc.wantErr == "" {
				if checkErr != nil {
					t.Fatalf("CheckCredentialStore(%q) = %v, want no error", tc.backend, checkErr)
				}

				return
			}

			if checkErr == nil || checkErr.Error() != tc.wantErr {
				t.Fatalf("CheckCredentialStore(%q) = %v, want %q", tc.backend, checkErr, tc.wantErr)
			}

			if advice := checkErr.Advice(); len(advice) == 0 || advice[0] != tc.wantAdvice {
				t.Errorf("advice = %q, want it to start with %q", advice, tc.wantAdvice)
			}
		})
	}
}

func TestUnknownCredentialStoreSurfacesOnFirstUse(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	directory := t.TempDir()

	application := app.New(
		app.WithPaths(config.Paths{
			ConfigFile:      filepath.Join(directory, "config.yaml"),
			CredentialsFile: filepath.Join(directory, "credentials.yaml"),
			LogFile:         filepath.Join(directory, "unifi.log"),
		}),
		app.WithEnvironment(func(key string) (string, bool) {
			if key == app.EnvCredentialStore {
				return "vault", true
			}

			return "", false
		}),
		app.WithConfigStore(configmocks.NewStore(config.Default())),
	)
	defer application.Close(ctx)

	_, getErr := application.Credentials().Get(ctx, "home")
	if getErr == nil || !strings.Contains(getErr.Error(), `UNIFI_CREDENTIAL_STORE is set to "vault"`) {
		t.Errorf("Get error = %v, want the unknown store named", getErr)
	}

	setErr := application.Credentials().Set(ctx, "home", credential.Secret{APIKey: "demo-key"})
	if setErr == nil || !strings.Contains(setErr.Error(), `UNIFI_CREDENTIAL_STORE is set to "vault"`) {
		t.Errorf("Set error = %v, want the unknown store named", setErr)
	}
}
