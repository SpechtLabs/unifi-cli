package theme_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/theme"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
	tuitheme "github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// userTheme is a valid theme file of the user's.
const userTheme = "name: homelab\ndescription: My own colors\nextends: nord\ndark:\n  primary: \"#FF8800\"\n"

// brokenTheme is a theme file with an invalid color.
const brokenTheme = "name: broken\ndark:\n  primary: orange\n"

// build returns the commands under test: the theme subject with extra
// options.
func build(options ...theme.Option) clitest.Build {
	return func(application *app.App) []*cobra.Command {
		all := append([]theme.Option{theme.WithApp(application)}, options...)

		return []*cobra.Command{theme.NewCommand(all...)}
	}
}

// environment returns a test environment with the user's theme files.
func environment(t *testing.T) *clitest.Env {
	t.Helper()

	env := clitest.New(t)
	env.Themes["homelab.yaml"] = &fstest.MapFile{Data: []byte(userTheme)}
	env.Themes["broken.yaml"] = &fstest.MapFile{Data: []byte(brokenTheme)}

	return env
}

func TestGet(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout []string
		wantStderr string
	}{
		{name: "list", args: nil, wantStdout: []string{"NAME", "nord", "built-in", "homelab", "user", "My own colors", "●  unifi"}},
		{name: "list alias", args: []string{}, wantStdout: []string{"tokyo-night"}},
		{name: "definition as yaml", args: []string{"nord"}, wantStdout: []string{"kind: Theme", "name: nord", "nord0: '#2E3440'"}},
		{name: "extends is merged", args: []string{"homelab"}, wantStdout: []string{"name: homelab", "primary: '#FF8800'", "nord0:"}},
		{name: "definition as json", args: []string{"nord", "--output", "json"}, wantStdout: []string{`"name": "nord"`}},
		{name: "unknown theme", args: []string{"neon"}, wantCode: 1, wantStderr: "unifi theme get"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			args := append([]string{"theme", "get"}, tc.args...)

			result := environment(t).RunCommands(t, build(), args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d\nstderr: %s", result.Code, tc.wantCode, result.Stderr)
			}

			for _, want := range tc.wantStdout {
				if !strings.Contains(result.Stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
				}
			}

			if !strings.Contains(result.Stderr, tc.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", result.Stderr, tc.wantStderr)
			}
		})
	}
}

func TestGetStructuredList(t *testing.T) {
	t.Parallel()

	env := environment(t)
	env.Config.File.Preferences.Theme = "homelab"

	result := env.RunCommands(t, build(), "themes", "ls", "--output", "json")

	var entries []struct {
		Name    string `json:"name"`
		Builtin bool   `json:"builtin"`
		Current bool   `json:"current"`
	}

	if decodeErr := json.Unmarshal([]byte(result.Stdout), &entries); decodeErr != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", decodeErr, result.Stdout)
	}

	current := []string{}

	for _, entry := range entries {
		if entry.Current {
			current = append(current, entry.Name)
		}

		if entry.Name == "homelab" && entry.Builtin {
			t.Error("the user's theme is reported as built-in")
		}
	}

	if len(entries) < 9 || len(current) != 1 || current[0] != "homelab" {
		t.Errorf("%d entries, current = %v; want at least 9 with homelab current", len(entries), current)
	}
}

func TestUse(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		theme      string
		wantCode   int
		wantStderr string
	}{
		{name: "built-in", theme: "dracula"},
		{name: "user theme", theme: "homelab"},
		{name: "unknown theme", theme: "neon", wantCode: 1, wantStderr: `Theme "neon" does not exist`},
		{name: "invalid theme file", theme: "broken", wantCode: 1, wantStderr: "dark variant"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := environment(t)

			result := env.RunCommands(t, build(), "theme", "use", tc.theme)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d\nstderr: %s", result.Code, tc.wantCode, result.Stderr)
			}

			if tc.wantCode != 0 {
				if !strings.Contains(result.Stderr, tc.wantStderr) {
					t.Errorf("stderr = %q, want it to contain %q", result.Stderr, tc.wantStderr)
				}

				if env.Config.File.Preferences.Theme != "unifi" || len(env.Config.Saves) != 0 {
					t.Errorf("a rejected theme was saved: %q", env.Config.File.Preferences.Theme)
				}

				return
			}

			if env.Config.File.Preferences.Theme != tc.theme {
				t.Errorf("theme = %q, want %q", env.Config.File.Preferences.Theme, tc.theme)
			}

			if !strings.Contains(result.Stdout, "Now using the theme") {
				t.Errorf("stdout = %q", result.Stdout)
			}
		})
	}
}

func TestPreview(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		configured string
		columns    string
		wantCode   int
		wantStdout []string
		wantStderr string
	}{
		{name: "configured theme in both schemes", wantStdout: []string{"unifi", "dark", "light", "DEVICE", "Traffic", "Top clients", "CPU"}},
		{name: "configured theme is followed", configured: "gruvbox", wantStdout: []string{"gruvbox"}},
		{name: "named theme", args: []string{"nord"}, wantStdout: []string{"nord", "Polar Night"}},
		{name: "global flag selects the theme", args: []string{"--theme", "dracula"}, wantStdout: []string{"dracula"}},
		{name: "side by side on a wide terminal", args: []string{"homelab"}, columns: "170", wantStdout: []string{"homelab"}},
		{name: "all themes", args: []string{"--all"}, wantStdout: []string{"catppuccin", "homelab", "tokyo-night", "Memory"}},
		{name: "structured output is the definition", args: []string{"nord", "--output", "json"}, wantStdout: []string{`"kind": "Theme"`}},
		{name: "all and a name conflict", args: []string{"nord", "--all"}, wantCode: 1, wantStderr: "takes no theme name"},
		{name: "unknown theme", args: []string{"neon"}, wantCode: 1, wantStderr: "does not exist"},
		{name: "invalid theme file", args: []string{"broken"}, wantCode: 1, wantStderr: "dark variant"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := environment(t)

			if tc.configured != "" {
				env.Config.File.Preferences.Theme = tc.configured
			}

			if tc.columns != "" {
				env.Environment["COLUMNS"] = tc.columns
			}

			args := append([]string{"theme", "preview"}, tc.args...)

			result := env.RunCommands(t, build(), args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d\nstderr: %s", result.Code, tc.wantCode, result.Stderr)
			}

			for _, want := range tc.wantStdout {
				if !strings.Contains(result.Stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
				}
			}

			if !strings.Contains(result.Stderr, tc.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", result.Stderr, tc.wantStderr)
			}

			if tc.columns == "" {
				return
			}

			for line := range strings.SplitSeq(strings.TrimRight(result.Stdout, "\n"), "\n") {
				if width := ansi.StringWidth(line); width > 170 {
					t.Errorf("line is %d cells wide, want at most 170", width)
				}
			}

			if !strings.Contains(result.Stdout, "dark") || strings.Count(strings.Split(result.Stdout, "\n")[1], "UniFi") != 2 {
				t.Errorf("the wide preview is not side by side:\n%s", result.Stdout)
			}
		})
	}
}

func TestPreviewAllSkipsBrokenThemes(t *testing.T) {
	t.Parallel()

	result := environment(t).RunCommands(t, build(), "theme", "preview", "--all")
	if result.Code != 0 {
		t.Fatalf("exit code = %d\nstderr: %s", result.Code, result.Stderr)
	}

	if strings.Contains(result.Stdout, "broken") {
		t.Errorf("the gallery shows a theme that does not load:\n%s", result.Stdout)
	}
}

func TestNew(t *testing.T) {
	t.Parallel()

	t.Run("scaffolds a theme that loads", func(t *testing.T) {
		t.Parallel()

		directory := filepath.Join(t.TempDir(), "themes")

		result := environment(t).RunCommands(t, build(theme.WithThemesDir(directory)), "theme", "new", "arctic", "--extends", "nord")
		if result.Code != 0 {
			t.Fatalf("exit code = %d\nstderr: %s", result.Code, result.Stderr)
		}

		path := filepath.Join(directory, "arctic.yaml")

		data, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("the theme file was not written: %v", readErr)
		}

		content := string(data)
		if !strings.HasPrefix(content, "# yaml-language-server: $schema="+appconfig.ThemeSchemaURL+"\n") {
			t.Errorf("the scaffold does not start with the schema comment:\n%s", content)
		}

		for _, want := range []string{"name: arctic", "extends: nord", `accent: "#88C0D0"`, "primary: p:accent", "# background: p:nord0", "# series: ["} {
			if !strings.Contains(content, want) {
				t.Errorf("the scaffold lacks %q:\n%s", want, content)
			}
		}

		if !strings.Contains(result.Stdout, path) || !strings.Contains(result.Stdout, "unifi theme preview arctic") {
			t.Errorf("stdout = %q, want the path and the next steps", result.Stdout)
		}

		catalog := tuitheme.Catalog{User: os.DirFS(directory)}

		for _, scheme := range []tuitheme.Scheme{tuitheme.Dark, tuitheme.Light} {
			resolved, resolveErr := catalog.Resolve("arctic", scheme)
			if resolveErr != nil {
				t.Fatalf("the scaffold does not resolve for %s: %v", scheme, resolveErr)
			}

			if resolved.Name != "arctic" {
				t.Errorf("resolved name = %q, want arctic", resolved.Name)
			}
		}
	})

	cases := []struct {
		name       string
		args       []string
		existing   bool
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "extends the default theme", args: []string{"homelab2"}, wantStdout: "Created the theme"},
		{name: "structured result", args: []string{"mine", "--output", "json"}, wantStdout: `"extends": "unifi"`},
		{name: "existing file is kept", args: []string{"taken"}, existing: true, wantCode: 1, wantStderr: "already exists"},
		{name: "invalid name", args: []string{"My Theme"}, wantCode: 1, wantStderr: "not a valid theme name"},
		{name: "path as name", args: []string{"../evil"}, wantCode: 1, wantStderr: "not a valid theme name"},
		{name: "unknown base", args: []string{"mine", "--extends", "neon"}, wantCode: 1, wantStderr: "--extends"},
		{name: "extends itself", args: []string{"nord", "--extends", "nord"}, wantCode: 1, wantStderr: "cannot extend itself"},
		{name: "missing name", args: nil, wantCode: 1, wantStderr: "<name>"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			directory := t.TempDir()
			taken := filepath.Join(directory, "taken.yaml")

			if tc.existing {
				if writeErr := os.WriteFile(taken, []byte("name: taken\n"), 0o600); writeErr != nil {
					t.Fatal(writeErr)
				}
			}

			args := append([]string{"theme", "new"}, tc.args...)

			result := environment(t).RunCommands(t, build(theme.WithThemesDir(directory)), args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d\nstderr: %s", result.Code, tc.wantCode, result.Stderr)
			}

			if !strings.Contains(result.Stdout, tc.wantStdout) {
				t.Errorf("stdout = %q, want it to contain %q", result.Stdout, tc.wantStdout)
			}

			if !strings.Contains(result.Stderr, tc.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", result.Stderr, tc.wantStderr)
			}

			if tc.existing {
				if data, _ := os.ReadFile(taken); string(data) != "name: taken\n" {
					t.Errorf("the existing theme file was changed: %q", data)
				}
			}

			if tc.wantCode != 0 && !tc.existing {
				if files, _ := os.ReadDir(directory); len(files) != 0 {
					t.Errorf("a failed scaffold left %d file(s) behind", len(files))
				}
			}
		})
	}
}

func TestPath(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	if result := env.RunCommands(t, build(), "theme", "path"); result.Stdout != "/config/themes\n" {
		t.Errorf("stdout = %q, want the themes directory", result.Stdout)
	}

	if result := env.RunCommands(t, build(), "theme", "path", "--output", "json"); !strings.Contains(result.Stdout, `"themesDir": "/config/themes"`) {
		t.Errorf("stdout = %q", result.Stdout)
	}
}

func TestStructureAndCompletion(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		args     []string
		wantCode int
		want     []string
	}{
		{name: "bare subject shows help", args: []string{"theme"}, want: []string{"Available Commands:", "preview"}},
		{name: "unknown verb fails", args: []string{"theme", "paint"}, wantCode: 1},
		{name: "use completes themes", args: []string{cobra.ShellCompRequestCmd, "theme", "use", ""}, want: []string{"nord\t", "homelab\tMy own colors"}},
		{name: "preview completes themes", args: []string{cobra.ShellCompRequestCmd, "theme", "preview", ""}, want: []string{"dracula\t"}},
		{name: "extends completes themes", args: []string{cobra.ShellCompRequestCmd, "theme", "new", "x", "--extends", ""}, want: []string{"gruvbox\t"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := environment(t).RunCommands(t, build(), tc.args...)
			if result.Code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d\nstderr: %s", result.Code, tc.wantCode, result.Stderr)
			}

			for _, want := range tc.want {
				if !strings.Contains(result.Stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, result.Stdout)
				}
			}
		})
	}
}
