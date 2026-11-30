package config_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/config/file"
)

func sample() config.File {
	sampleFile := config.Default()
	sampleFile.CurrentContext = "home"
	sampleFile.SetAccount(config.Account{Name: "cloud", Type: config.AccountCloud, Email: "me@example.com"})
	sampleFile.SetAccount(config.Account{Name: "lab", Type: config.AccountLocal})
	sampleFile.SetController(config.Controller{Name: "udm", ConsoleID: "console-1"})
	sampleFile.SetController(config.Controller{Name: "lab", Address: "https://192.168.1.1", InsecureSkipTLSVerify: true})
	sampleFile.SetContext(config.Context{Name: "home", Account: "cloud", Controller: "udm", Site: "Default"})
	sampleFile.SetContext(config.Context{Name: "lake", Account: "cloud", Controller: "udm", Site: "Lake House"})
	sampleFile.SetContext(config.Context{Name: "lab", Account: "lab", Controller: "lab"})

	return sampleFile
}

func TestResolve(t *testing.T) {
	t.Parallel()

	broken := sample()
	broken.SetContext(config.Context{Name: "orphan", Account: "gone", Controller: "udm"})

	cases := []struct {
		name      string
		file      config.File
		context   string
		wantSite  string
		wantError bool
	}{
		{name: "empty name selects the current context", file: sample(), context: "", wantSite: "Default"},
		{name: "named context", file: sample(), context: "lake", wantSite: "Lake House"},
		{name: "unknown context", file: sample(), context: "nope", wantError: true},
		{name: "no current context", file: config.Default(), context: "", wantError: true},
		{name: "context with a missing account", file: broken, context: "orphan", wantError: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			resolved, resolveErr := tc.file.Resolve(tc.context)
			if tc.wantError {
				if resolveErr == nil {
					t.Fatalf("Resolve succeeded, want an error")
				}

				if len(resolveErr.Advice()) == 0 {
					t.Errorf("the error carries no advice")
				}

				return
			}

			if resolveErr != nil {
				t.Fatalf("Resolve failed: %v", resolveErr)
			}

			if resolved.Context.Site != tc.wantSite {
				t.Errorf("site = %q, want %q", resolved.Context.Site, tc.wantSite)
			}
		})
	}
}

func TestDeleteContext(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name            string
		delete          string
		wantExisted     bool
		wantAccounts    []string
		wantCurrent     string
		wantControllers int
	}{
		{name: "shared account and controller stay", delete: "lake", wantExisted: true, wantCurrent: "home", wantControllers: 2},
		{name: "last user removes account and controller", delete: "lab", wantExisted: true, wantAccounts: []string{"lab"}, wantCurrent: "home", wantControllers: 1},
		{name: "deleting the current context clears it", delete: "home", wantExisted: true, wantCurrent: "", wantControllers: 2},
		{name: "unknown context", delete: "nope", wantExisted: false, wantCurrent: "home", wantControllers: 2},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			sampleFile := sample()

			removed, existed := sampleFile.DeleteContext(tc.delete)
			if existed != tc.wantExisted {
				t.Errorf("existed = %v, want %v", existed, tc.wantExisted)
			}

			if len(removed) != len(tc.wantAccounts) {
				t.Errorf("removed accounts = %v, want %v", removed, tc.wantAccounts)
			}

			if sampleFile.CurrentContext != tc.wantCurrent {
				t.Errorf("current context = %q, want %q", sampleFile.CurrentContext, tc.wantCurrent)
			}

			if len(sampleFile.Controllers) != tc.wantControllers {
				t.Errorf("controllers = %d, want %d", len(sampleFile.Controllers), tc.wantControllers)
			}
		})
	}
}

func TestRenameContext(t *testing.T) {
	t.Parallel()

	sampleFile := sample()

	if renameErr := sampleFile.RenameContext("home", "main"); renameErr != nil {
		t.Fatalf("RenameContext failed: %v", renameErr)
	}

	if sampleFile.CurrentContext != "main" {
		t.Errorf("current context = %q, want main", sampleFile.CurrentContext)
	}

	if renameErr := sampleFile.RenameContext("main", "lake"); renameErr == nil {
		t.Errorf("renaming onto an existing context succeeded")
	}

	if renameErr := sampleFile.RenameContext("nope", "x"); renameErr == nil {
		t.Errorf("renaming an unknown context succeeded")
	}
}

func TestResolvePaths(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		env        map[string]string
		wantConfig string
		wantThemes string
		wantLog    string
	}{
		{
			name:       "defaults live under the home directory",
			wantConfig: "/home/u/.config/unifi-cli/config.yaml",
			wantThemes: "/home/u/.config/unifi-cli/themes",
			wantLog:    "/home/u/.local/state/unifi-cli/unifi.log",
		},
		{
			name:       "xdg directories are honored",
			env:        map[string]string{"XDG_CONFIG_HOME": "/xdg/config", "XDG_STATE_HOME": "/xdg/state"},
			wantConfig: "/xdg/config/unifi-cli/config.yaml",
			wantThemes: "/xdg/config/unifi-cli/themes",
			wantLog:    "/xdg/state/unifi-cli/unifi.log",
		},
		{
			name:       "UNIFI_CONFIG moves the file and its siblings",
			env:        map[string]string{"UNIFI_CONFIG": "/work/unifi.yaml"},
			wantConfig: "/work/unifi.yaml",
			wantThemes: "/work/themes",
			wantLog:    "/home/u/.local/state/unifi-cli/unifi.log",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			paths := config.ResolvePaths("/home/u", func(key string) (string, bool) {
				value, set := tc.env[key]
				return value, set
			})

			if filepath.ToSlash(paths.ConfigFile) != tc.wantConfig {
				t.Errorf("config file = %q, want %q", paths.ConfigFile, tc.wantConfig)
			}

			if filepath.ToSlash(paths.ThemesDir) != tc.wantThemes {
				t.Errorf("themes dir = %q, want %q", paths.ThemesDir, tc.wantThemes)
			}

			if filepath.ToSlash(paths.LogFile) != tc.wantLog {
				t.Errorf("log file = %q, want %q", paths.LogFile, tc.wantLog)
			}
		})
	}
}

func TestFileStoreRoundTrip(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "nested", "config.yaml")
	store := file.New(path)

	fresh, loadErr := store.Load(t.Context())
	if loadErr != nil {
		t.Fatalf("Load of a missing file failed: %v", loadErr)
	}

	if fresh.Preferences.Theme != "unifi" {
		t.Errorf("a missing file does not load as the defaults")
	}

	if saveErr := store.Save(t.Context(), sample()); saveErr != nil {
		t.Fatalf("Save failed: %v", saveErr)
	}

	info, statErr := os.Stat(path)
	if statErr != nil {
		t.Fatalf("stat failed: %v", statErr)
	}

	if info.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %v, want 0600", info.Mode().Perm())
	}

	loaded, reloadErr := store.Load(t.Context())
	if reloadErr != nil {
		t.Fatalf("Load failed: %v", reloadErr)
	}

	if loaded.CurrentContext != "home" || len(loaded.Contexts) != 3 {
		t.Errorf("the loaded file differs from the saved one: %+v", loaded)
	}
}

func TestFileStoreRejectsUnknownFields(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.yaml")
	if writeErr := os.WriteFile(path, []byte("currentContxt: home\n"), 0o600); writeErr != nil {
		t.Fatalf("write failed: %v", writeErr)
	}

	_, loadErr := file.New(path).Load(t.Context())
	if loadErr == nil {
		t.Fatalf("Load accepted a misspelled field")
	}

	if len(loadErr.Advice()) == 0 {
		t.Errorf("the error carries no advice")
	}
}

func TestSchemasAreValidJSON(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		generate func() ([]byte, error)
	}{
		{name: "config", generate: func() ([]byte, error) { schema, schemaErr := config.Schema(); return schema, asError(schemaErr) }},
		{name: "theme", generate: func() ([]byte, error) { schema, schemaErr := config.ThemeSchema(); return schema, asError(schemaErr) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			schema, schemaErr := tc.generate()
			if schemaErr != nil {
				t.Fatalf("schema generation failed: %v", schemaErr)
			}

			var decoded map[string]any
			if decodeErr := json.Unmarshal(schema, &decoded); decodeErr != nil {
				t.Fatalf("the schema is not JSON: %v", decodeErr)
			}

			if _, hasProperties := decoded["properties"]; !hasProperties {
				t.Errorf("the schema has no properties")
			}
		})
	}
}

// asError converts a possibly nil humane error into a plain error without
// the typed-nil trap.
func asError(humaneErr interface{ Error() string }) error {
	if humaneErr == nil {
		return nil
	}

	return errorString(humaneErr.Error())
}

type errorString string

func (message errorString) Error() string { return string(message) }
