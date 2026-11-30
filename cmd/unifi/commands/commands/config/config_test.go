package config_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v4"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/config"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
)

// build returns the commands under test: the config subject with extra
// options.
func build(options ...config.Option) clitest.Build {
	return func(application *app.App) []*cobra.Command {
		all := append([]config.Option{config.WithApp(application)}, options...)

		return []*cobra.Command{config.NewCommand(all...)}
	}
}

// writeEditor returns an editor that replaces the file with content.
func writeEditor(content string) config.Editor {
	return func(_ context.Context, _ *cobra.Command, path string) error {
		return os.WriteFile(path, []byte(content), 0o600)
	}
}

// readFile returns a file's content, or "" when it does not exist.
func readFile(t *testing.T, path string) string {
	t.Helper()

	data, readErr := os.ReadFile(path)
	if errors.Is(readErr, os.ErrNotExist) {
		return ""
	}

	if readErr != nil {
		t.Fatalf("read %s: %v", path, readErr)
	}

	return string(data)
}

func TestStructure(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "bare subject shows help", args: []string{"config"}, wantStdout: "Available Commands:"},
		{name: "unknown verb fails with a suggestion", args: []string{"config", "vie"}, wantCode: 1, wantStderr: "unifi config view"},
		{name: "view takes no arguments", args: []string{"config", "view", "extra"}, wantCode: 1},
		{name: "set needs a value", args: []string{"config", "set", "theme"}, wantCode: 1, wantStderr: "<key> <value>"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := clitest.New(t).RunCommands(t, build(), tc.args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d\nstderr: %s", result.Code, tc.wantCode, result.Stderr)
			}

			if !strings.Contains(result.Stdout, tc.wantStdout) {
				t.Errorf("stdout = %q, want it to contain %q", result.Stdout, tc.wantStdout)
			}

			if !strings.Contains(result.Stderr, tc.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", result.Stderr, tc.wantStderr)
			}
		})
	}
}

func TestView(t *testing.T) {
	t.Parallel()

	t.Run("yaml by default", func(t *testing.T) {
		t.Parallel()

		env := clitest.New(t)
		result := env.RunCommands(t, build(), "config", "view")

		if result.Code != 0 {
			t.Fatalf("exit code = %d\nstderr: %s", result.Code, result.Stderr)
		}

		var file appconfig.File
		if decodeErr := yaml.Unmarshal([]byte(result.Stdout), &file); decodeErr != nil {
			t.Fatalf("stdout is not YAML: %v\n%s", decodeErr, result.Stdout)
		}

		if file.CurrentContext != clitest.ContextHome || len(file.Contexts) != 3 {
			t.Errorf("view = current %q with %d contexts, want %q with 3", file.CurrentContext, len(file.Contexts), clitest.ContextHome)
		}

		if file.Preferences.Theme != "unifi" || len(file.Preferences.Dashboard.Rows) == 0 {
			t.Errorf("view lacks the defaults: theme %q, %d dashboard rows", file.Preferences.Theme, len(file.Preferences.Dashboard.Rows))
		}

		if strings.Contains(result.Stdout, "demo-api-key") {
			t.Error("view printed an API key")
		}
	})

	t.Run("json", func(t *testing.T) {
		t.Parallel()

		result := clitest.New(t).RunCommands(t, build(), "config", "view", "--output", "json")

		var file appconfig.File
		if decodeErr := json.Unmarshal([]byte(result.Stdout), &file); decodeErr != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", decodeErr, result.Stdout)
		}

		if file.Kind != appconfig.KindConfig {
			t.Errorf("kind = %q, want %q", file.Kind, appconfig.KindConfig)
		}
	})
}

func TestPath(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	text := env.RunCommands(t, build(), "config", "path")
	for _, want := range []string{"/config/config.yaml", "/config/themes", "/state/unifi.log", "/config/credentials.yaml"} {
		if !strings.Contains(text.Stdout, want) {
			t.Errorf("stdout = %q, want it to contain %q", text.Stdout, want)
		}
	}

	structured := env.RunCommands(t, build(), "config", "path", "--output", "json")

	var paths map[string]string
	if decodeErr := json.Unmarshal([]byte(structured.Stdout), &paths); decodeErr != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", decodeErr, structured.Stdout)
	}

	if paths["logFile"] != "/state/unifi.log" || paths["themesDir"] != "/config/themes" {
		t.Errorf("paths = %v", paths)
	}
}

func TestSchema(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		kind      string
		wantCode  int
		wantID    string
		wantError string
	}{
		{name: "config", kind: "config", wantID: appconfig.SchemaURL},
		{name: "theme", kind: "theme", wantID: appconfig.ThemeSchemaURL},
		{name: "unknown", kind: "dashboard", wantCode: 1, wantError: "no schema for"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := clitest.New(t).RunCommands(t, build(), "config", "schema", tc.kind)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d\nstderr: %s", result.Code, tc.wantCode, result.Stderr)
			}

			if tc.wantCode != 0 {
				if !strings.Contains(result.Stderr, tc.wantError) {
					t.Errorf("stderr = %q, want it to contain %q", result.Stderr, tc.wantError)
				}

				return
			}

			var schema map[string]any
			if decodeErr := json.Unmarshal([]byte(result.Stdout), &schema); decodeErr != nil {
				t.Fatalf("stdout is not JSON: %v", decodeErr)
			}

			if schema["$id"] != tc.wantID {
				t.Errorf("$id = %v, want %s", schema["$id"], tc.wantID)
			}
		})
	}
}

func TestGet(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "one key prints the bare value", args: []string{"theme"}, wantStdout: "unifi\n"},
		{name: "nested key", args: []string{"log.level"}, wantStdout: "info\n"},
		{name: "key is case-insensitive", args: []string{"colorscheme"}, wantStdout: "auto\n"},
		{name: "the path as config view shows it", args: []string{"preferences.theme"}, wantStdout: "unifi\n"},
		{name: "a nested path with the prefix, in any case", args: []string{"Preferences.Log.Level"}, wantStdout: "info\n"},
		{name: "the prefix alone is not a key", args: []string{"preferences."}, wantCode: 1, wantStderr: "is not a preference key"},
		{name: "json", args: []string{"dashboard.refresh", "--output", "json"}, wantStdout: `"value": "5s"`},
		{name: "list names every key", args: nil, wantStdout: "telemetry.otlpEndpoint"},
		{name: "unknown key", args: []string{"tint"}, wantCode: 1, wantStderr: "prompt.format"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			args := append([]string{"config", "get"}, tc.args...)

			result := clitest.New(t).RunCommands(t, build(), args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d\nstderr: %s", result.Code, tc.wantCode, result.Stderr)
			}

			if tc.wantStdout != "" && !strings.Contains(result.Stdout, tc.wantStdout) {
				t.Errorf("stdout = %q, want it to contain %q", result.Stdout, tc.wantStdout)
			}

			if !strings.Contains(result.Stderr, tc.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", result.Stderr, tc.wantStderr)
			}
		})
	}
}

func TestSet(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		key        string
		value      string
		wantCode   int
		wantStderr string
		check      func(preferences appconfig.Preferences) bool
	}{
		{name: "theme", key: "theme", value: "nord", check: func(p appconfig.Preferences) bool { return p.Theme == "nord" }},
		{name: "enum is normalized", key: "colorScheme", value: "DARK", check: func(p appconfig.Preferences) bool { return p.ColorScheme == appconfig.SchemeDark }},
		{name: "output", key: "output", value: "json", check: func(p appconfig.Preferences) bool { return p.Output == "json" }},
		{name: "glyphs", key: "glyphs", value: "ascii", check: func(p appconfig.Preferences) bool { return p.Glyphs == "ascii" }},
		{name: "glyphs cleared", key: "glyphs", value: "", check: func(p appconfig.Preferences) bool { return p.Glyphs == "" }},
		{name: "log level", key: "log.level", value: "debug", check: func(p appconfig.Preferences) bool { return p.Log.Level == "debug" }},
		{name: "endpoint", key: "telemetry.otlpEndpoint", value: "http://localhost:4318", check: func(p appconfig.Preferences) bool { return p.Telemetry.OTLPEndpoint == "http://localhost:4318" }},
		{name: "prompt format", key: "prompt.format", value: "{context} · {site}", check: func(p appconfig.Preferences) bool { return p.Prompt.Format == "{context} · {site}" }},
		{name: "refresh", key: "dashboard.refresh", value: "30s", check: func(p appconfig.Preferences) bool { return p.Dashboard.Refresh == "30s" }},
		{name: "unknown theme", key: "theme", value: "neon", wantCode: 1, wantStderr: "tokyo-night"},
		{name: "unknown enum value", key: "output", value: "xml", wantCode: 1, wantStderr: "text, wide, json, yaml"},
		{name: "empty value of a required key", key: "theme", value: "", wantCode: 1, wantStderr: "cannot be empty"},
		{name: "endpoint without scheme", key: "telemetry.otlpEndpoint", value: "localhost:4318", wantCode: 1, wantStderr: "http://localhost:4318"},
		{name: "refresh is not a duration", key: "dashboard.refresh", value: "fast", wantCode: 1, wantStderr: "not a duration"},
		{name: "refresh too short", key: "dashboard.refresh", value: "10ms", wantCode: 1, wantStderr: "too short"},
		{name: "unknown placeholder", key: "prompt.format", value: "{cluster}", wantCode: 1, wantStderr: "{context}"},
		{name: "unknown key", key: "telemetry", value: "on", wantCode: 1, wantStderr: "not a preference key"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)

			result := env.RunCommands(t, build(), "config", "set", tc.key, tc.value)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d\nstderr: %s", result.Code, tc.wantCode, result.Stderr)
			}

			if tc.wantCode != 0 {
				if !strings.Contains(result.Stderr, tc.wantStderr) {
					t.Errorf("stderr = %q, want it to contain %q", result.Stderr, tc.wantStderr)
				}

				if len(env.Config.Saves) != 0 {
					t.Error("a rejected value was saved")
				}

				return
			}

			if len(env.Config.Saves) != 1 || !tc.check(env.Config.File.Preferences) {
				t.Errorf("preferences after set = %+v (%d saves)", env.Config.File.Preferences, len(env.Config.Saves))
			}

			if len(env.Config.File.Contexts) != 3 {
				t.Errorf("set lost contexts: %d left", len(env.Config.File.Contexts))
			}
		})
	}
}

func TestSetStructured(t *testing.T) {
	t.Parallel()

	result := clitest.New(t).RunCommands(t, build(), "config", "set", "theme", "dracula", "--output", "json")

	var changed map[string]string
	if decodeErr := json.Unmarshal([]byte(result.Stdout), &changed); decodeErr != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", decodeErr, result.Stdout)
	}

	if changed["key"] != "theme" || changed["value"] != "dracula" {
		t.Errorf("result = %v", changed)
	}
}

func TestInit(t *testing.T) {
	t.Parallel()

	t.Run("writes a starter that loads as the current configuration", func(t *testing.T) {
		t.Parallel()

		env := clitest.New(t)
		path := filepath.Join(t.TempDir(), "nested", "config.yaml")

		result := env.RunCommands(t, build(config.WithConfigFile(path)), "config", "init")
		if result.Code != 0 {
			t.Fatalf("exit code = %d\nstderr: %s", result.Code, result.Stderr)
		}

		content := readFile(t, path)
		for _, want := range []string{
			"# yaml-language-server: $schema=" + appconfig.SchemaURL,
			"currentContext: home",
			"  # Theme variant",
			"  # glyphs: ascii",
			"    # otlpEndpoint: http://localhost:4318",
			"type: top-clients",
		} {
			if !strings.Contains(content, want) {
				t.Errorf("starter lacks %q:\n%s", want, content)
			}
		}

		var file appconfig.File

		decoder := yaml.NewDecoder(strings.NewReader(content))
		decoder.KnownFields(true)

		if decodeErr := decoder.Decode(&file); decodeErr != nil {
			t.Fatalf("starter does not parse: %v\n%s", decodeErr, content)
		}

		want, _ := yaml.Marshal(env.Config.File.WithDefaults())
		got, _ := yaml.Marshal(file.WithDefaults())

		if string(got) != string(want) {
			t.Errorf("starter does not round-trip the configuration.\n--- got ---\n%s\n--- want ---\n%s", got, want)
		}

		info, statErr := os.Stat(path)
		if statErr != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("starter permissions = %v (%v), want 0600", info.Mode().Perm(), statErr)
		}
	})

	t.Run("fresh installation gets commented examples", func(t *testing.T) {
		t.Parallel()

		env := clitest.New(t)
		env.Config.File = appconfig.Default()
		path := filepath.Join(t.TempDir(), "config.yaml")

		if result := env.RunCommands(t, build(config.WithConfigFile(path)), "config", "init"); result.Code != 0 {
			t.Fatalf("exit code = %d\nstderr: %s", result.Code, result.Stderr)
		}

		content := readFile(t, path)
		for _, want := range []string{"# currentContext: home", "# accounts:", "# controllers:", "# contexts:"} {
			if !strings.Contains(content, want) {
				t.Errorf("starter lacks %q", want)
			}
		}

		var file appconfig.File

		decoder := yaml.NewDecoder(strings.NewReader(content))
		decoder.KnownFields(true)

		if decodeErr := decoder.Decode(&file); decodeErr != nil {
			t.Fatalf("starter does not parse: %v", decodeErr)
		}

		want, _ := yaml.Marshal(appconfig.Default())
		got, _ := yaml.Marshal(file.WithDefaults())

		if string(got) != string(want) {
			t.Errorf("starter differs from the default configuration.\n--- got ---\n%s\n--- want ---\n%s", got, want)
		}
	})

	t.Run("refuses to overwrite without --force", func(t *testing.T) {
		t.Parallel()

		env := clitest.New(t)
		path := filepath.Join(t.TempDir(), "config.yaml")

		if writeErr := os.WriteFile(path, []byte("kind: Config\n"), 0o600); writeErr != nil {
			t.Fatal(writeErr)
		}

		refused := env.RunCommands(t, build(config.WithConfigFile(path)), "config", "init")
		if refused.Code != 1 || !strings.Contains(refused.Stderr, "--force") {
			t.Fatalf("exit code = %d, stderr = %q; want 1 with --force advice", refused.Code, refused.Stderr)
		}

		if readFile(t, path) != "kind: Config\n" {
			t.Error("the existing file was changed")
		}

		forced := env.RunCommands(t, build(config.WithConfigFile(path)), "config", "init", "--force", "--output", "json")
		if forced.Code != 0 || !strings.Contains(forced.Stdout, `"overwritten": true`) {
			t.Fatalf("exit code = %d, stdout = %q, stderr = %q", forced.Code, forced.Stdout, forced.Stderr)
		}

		if !strings.Contains(readFile(t, path), "name: lake") {
			t.Error("--force did not carry the contexts over")
		}
	})
}

func TestEdit(t *testing.T) {
	t.Parallel()

	const original = "apiVersion: unifi.specht-labs.de/v1alpha1\nkind: Config\npreferences:\n  theme: unifi\n"

	cases := []struct {
		name         string
		existing     string
		editor       config.Editor
		wantCode     int
		wantStdout   string
		wantStderr   string
		wantFile     string
		wantRejected string
	}{
		{
			name:       "valid edit is kept",
			existing:   original,
			editor:     writeEditor(strings.Replace(original, "unifi\n", "nord\n", 1)),
			wantStdout: "Saved the configuration",
			wantFile:   strings.Replace(original, "unifi\n", "nord\n", 1),
		},
		{
			name:       "unchanged file",
			existing:   original,
			editor:     func(context.Context, *cobra.Command, string) error { return nil },
			wantStdout: "not changed",
			wantFile:   original,
		},
		{
			name:         "unknown field is rejected and the file left as it was",
			existing:     original,
			editor:       writeEditor(original + "  tint: blue\n"),
			wantCode:     1,
			wantStderr:   "the configuration was left as it was",
			wantFile:     original,
			wantRejected: original + "  tint: blue\n",
		},
		{
			name:         "unknown theme is rejected",
			existing:     original,
			editor:       writeEditor(strings.Replace(original, "unifi\n", "neon\n", 1)),
			wantCode:     1,
			wantStderr:   `"neon" is not a valid value for "theme"`,
			wantFile:     original,
			wantRejected: strings.Replace(original, "unifi\n", "neon\n", 1),
		},
		{
			name:         "dangling current context is rejected",
			existing:     original,
			editor:       writeEditor(original + "currentContext: nowhere\n"),
			wantCode:     1,
			wantStderr:   `Context "nowhere" does not exist`,
			wantFile:     original,
			wantRejected: original + "currentContext: nowhere\n",
		},
		{
			name:       "failing editor leaves the file alone",
			existing:   original,
			editor:     func(context.Context, *cobra.Command, string) error { return errors.New("exit status 1") },
			wantCode:   1,
			wantStderr: "did not exit cleanly",
			wantFile:   original,
		},
		{
			name:     "missing file is seeded with the starter and removed when unchanged",
			existing: "",
			editor: func(_ context.Context, _ *cobra.Command, path string) error {
				data, readErr := os.ReadFile(path)
				if readErr != nil {
					return readErr
				}

				if !strings.Contains(string(data), "# unifi-cli configuration.") {
					return errors.New("the editor was not given the starter configuration")
				}

				return nil
			},
			wantStdout: "not changed",
			wantFile:   "",
		},
		{
			name:       "missing file is created by a valid edit",
			existing:   "",
			editor:     writeEditor(original),
			wantStdout: "Saved the configuration",
			wantFile:   original,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "config.yaml")
			if tc.existing != "" {
				if writeErr := os.WriteFile(path, []byte(tc.existing), 0o600); writeErr != nil {
					t.Fatal(writeErr)
				}
			}

			result := clitest.New(t).RunCommands(t, build(config.WithConfigFile(path), config.WithEditor(tc.editor)), "config", "edit")
			if result.Code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d\nstdout: %s\nstderr: %s", result.Code, tc.wantCode, result.Stdout, result.Stderr)
			}

			if !strings.Contains(result.Stdout, tc.wantStdout) {
				t.Errorf("stdout = %q, want it to contain %q", result.Stdout, tc.wantStdout)
			}

			if !strings.Contains(result.Stderr, tc.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", result.Stderr, tc.wantStderr)
			}

			if got := readFile(t, path); got != tc.wantFile {
				t.Errorf("file after edit = %q, want %q", got, tc.wantFile)
			}

			if got := readFile(t, path+".rejected"); got != tc.wantRejected {
				t.Errorf("rejected file = %q, want %q", got, tc.wantRejected)
			}
		})
	}
}

func TestEditRunsTheConfiguredEditor(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	path := filepath.Join(directory, "config.yaml")
	script := filepath.Join(directory, "editor.sh")

	if writeErr := os.WriteFile(path, []byte("kind: Config\n"), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}

	if writeErr := os.WriteFile(script, []byte("#!/bin/sh\nprintf 'kind: Config\\npreferences:\\n  theme: %s\\n' \"$1\" > \"$2\"\n"), 0o700); writeErr != nil {
		t.Fatal(writeErr)
	}

	env := clitest.New(t)
	env.Environment["EDITOR"] = "false"
	env.Environment["VISUAL"] = script + " gruvbox"

	result := env.RunCommands(t, build(config.WithConfigFile(path)), "config", "edit")
	if result.Code != 0 {
		t.Fatalf("exit code = %d\nstderr: %s", result.Code, result.Stderr)
	}

	if got := readFile(t, path); !strings.Contains(got, "theme: gruvbox") {
		t.Errorf("file after edit = %q, want the editor's content", got)
	}
}

func TestCompletion(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args []string
		want []string
		deny string
	}{
		{name: "get completes keys", args: []string{"config", "get", ""}, want: []string{"theme\t", "dashboard.refresh\t"}},
		{name: "set completes keys", args: []string{"config", "set", ""}, want: []string{"log.level\t"}},
		{name: "set completes enumerated values", args: []string{"config", "set", "colorScheme", ""}, want: []string{"auto", "dark", "light"}, deny: "theme\t"},
		{name: "set completes theme names", args: []string{"config", "set", "theme", ""}, want: []string{"nord", "tokyo-night"}},
		{name: "schema completes kinds", args: []string{"config", "schema", ""}, want: []string{"config\t", "theme\t"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			args := append([]string{cobra.ShellCompRequestCmd}, tc.args...)
			result := clitest.New(t).RunCommands(t, build(), args...)

			for _, want := range tc.want {
				if !strings.Contains(result.Stdout, want) {
					t.Errorf("completions = %q, want them to contain %q", result.Stdout, want)
				}
			}

			if tc.deny != "" && strings.Contains(result.Stdout, tc.deny) {
				t.Errorf("completions = %q, want them not to contain %q", result.Stdout, tc.deny)
			}
		})
	}
}
