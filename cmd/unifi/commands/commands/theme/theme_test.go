package theme_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/charmbracelet/x/ansi"
	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/theme"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	supportmocks "github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support/mocks"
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

func TestUsePicker(t *testing.T) {
	t.Parallel()

	const question = "Which theme do you want to use?"

	t.Run("on a terminal the theme is picked from the list", func(t *testing.T) {
		t.Parallel()

		env := environment(t)
		prompter := supportmocks.NewPrompter()
		prompter.Selections[question] = "nord"

		result := env.RunCommands(t, build(theme.WithPrompter(prompter)), "theme", "use")
		if result.Code != 0 {
			t.Fatalf("exit code %d: %s", result.Code, result.Stderr)
		}

		file, _ := env.Config.Load(t.Context())
		if file.Preferences.Theme != "nord" {
			t.Errorf("theme = %q, want nord", file.Preferences.Theme)
		}

		request := prompter.Requests[0]
		if request.Choices[request.Selected].Label != "unifi" || request.Choices[request.Selected].Detail == "" {
			t.Errorf("the picker does not start on the current theme with its description: %+v", request.Choices[request.Selected])
		}
	})

	t.Run("without a terminal the themes are named", func(t *testing.T) {
		t.Parallel()

		result := environment(t).RunCommands(t, build(), "theme", "use")
		if result.Code != 1 || !strings.Contains(result.Stderr, "needs the name of a theme") || !strings.Contains(result.Stderr, "nord") {
			t.Errorf("code %d, stderr:\n%s", result.Code, result.Stderr)
		}
	})
}

func TestCreateEditDelete(t *testing.T) {
	t.Parallel()

	// writing returns an editor that replaces the file with content.
	writing := func(content string) support.Editor {
		return func(_ *cobra.Command, path string) humane.Error {
			if writeErr := os.WriteFile(path, []byte(content), 0o600); writeErr != nil {
				return humane.Wrap(writeErr, "The test editor could not write.", "Fix the test.")
			}

			return nil
		}
	}

	// installed returns an environment whose themes directory is real and
	// holds the theme "homelab", and is also what the catalog reads.
	installed := func(t *testing.T) (*clitest.Env, string) {
		t.Helper()

		directory := t.TempDir()
		if writeErr := os.WriteFile(filepath.Join(directory, "homelab.yaml"), []byte(userTheme), 0o600); writeErr != nil {
			t.Fatalf("install the theme: %v", writeErr)
		}

		return environment(t), directory
	}

	t.Run("create is the verb and new still works", func(t *testing.T) {
		t.Parallel()

		for _, verb := range []string{"create", "new"} {
			directory := t.TempDir()

			result := environment(t).RunCommands(t, build(theme.WithThemesDir(directory)), "theme", verb, "arctic", "--extends", "nord")
			if result.Code != 0 {
				t.Fatalf("theme %s: %s", verb, result.Stderr)
			}

			if _, statErr := os.Stat(filepath.Join(directory, "arctic.yaml")); statErr != nil {
				t.Errorf("theme %s wrote no file: %v", verb, statErr)
			}
		}

		help := environment(t).RunCommands(t, build(), "theme", "--help").Stdout
		if !strings.Contains(help, "  create ") || strings.Contains(help, "  new ") {
			t.Errorf("help does not list create as the verb:\n%s", help)
		}
	})

	t.Run("edit saves a valid theme", func(t *testing.T) {
		t.Parallel()

		env, directory := installed(t)
		edited := strings.Replace(userTheme, "description:", "description: edited,", 1)

		result := env.RunCommands(t, build(theme.WithThemesDir(directory), theme.WithEditor(writing(edited))), "theme", "edit", "homelab")
		if result.Code != 0 || !strings.Contains(result.Stdout, `Saved the theme "homelab".`) {
			t.Fatalf("code %d: %s%s", result.Code, result.Stdout, result.Stderr)
		}

		saved, _ := os.ReadFile(filepath.Join(directory, "homelab.yaml"))
		if string(saved) != edited {
			t.Errorf("the file was not replaced")
		}

		if listed, _ := os.ReadDir(directory); len(listed) != 1 {
			t.Errorf("working copies were left behind: %v", listed)
		}
	})

	t.Run("edit refuses a broken theme and keeps the old one", func(t *testing.T) {
		t.Parallel()

		env, directory := installed(t)

		result := env.RunCommands(t, build(theme.WithThemesDir(directory), theme.WithEditor(writing(brokenTheme))), "theme", "edit", "homelab")
		if result.Code != 1 || !strings.Contains(result.Stderr, "as it was") {
			t.Fatalf("code %d: %s", result.Code, result.Stderr)
		}

		kept, _ := os.ReadFile(filepath.Join(directory, "homelab.yaml"))
		if string(kept) != userTheme {
			t.Errorf("a broken edit replaced the theme")
		}
	})

	t.Run("an unchanged edit says so", func(t *testing.T) {
		t.Parallel()

		env, directory := installed(t)

		result := env.RunCommands(t, build(theme.WithThemesDir(directory), theme.WithEditor(writing(userTheme))), "theme", "edit", "homelab")
		if result.Code != 0 || !strings.Contains(result.Stdout, "was not changed") {
			t.Errorf("code %d: %s%s", result.Code, result.Stdout, result.Stderr)
		}
	})

	t.Run("delete removes a user theme after confirmation and resets the preference", func(t *testing.T) {
		t.Parallel()

		env, directory := installed(t)
		env.Config.File.Preferences.Theme = "homelab"

		refused := env.RunCommands(t, build(theme.WithThemesDir(directory)), "theme", "delete", "homelab")
		if refused.Code != 1 || !strings.Contains(refused.Stderr, "--yes") {
			t.Fatalf("without --yes: code %d: %s", refused.Code, refused.Stderr)
		}

		result := env.RunCommands(t, build(theme.WithThemesDir(directory)), "theme", "delete", "homelab", "--yes")
		if result.Code != 0 || !strings.Contains(result.Stdout, `Deleted the theme "homelab".`) || !strings.Contains(result.Stdout, `now uses "unifi"`) {
			t.Fatalf("code %d: %s%s", result.Code, result.Stdout, result.Stderr)
		}

		if _, statErr := os.Stat(filepath.Join(directory, "homelab.yaml")); statErr == nil {
			t.Errorf("the theme file is still there")
		}

		if file, _ := env.Config.Load(t.Context()); file.Preferences.Theme != "unifi" {
			t.Errorf("the preference still names the deleted theme")
		}
	})

	refusals := []struct {
		name string
		args []string
		want string
	}{
		{name: "a built-in theme cannot be edited", args: []string{"theme", "edit", "nord"}, want: `"nord" is a built-in theme and cannot be edited.`},
		{name: "a built-in theme cannot be deleted", args: []string{"theme", "delete", "nord", "--yes"}, want: `"nord" is a built-in theme and cannot be deleted.`},
		{name: "a theme that does not exist", args: []string{"theme", "delete", "attic", "--yes"}, want: `You have no theme named "attic".`},
	}

	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env, directory := installed(t)

			result := env.RunCommands(t, build(theme.WithThemesDir(directory), theme.WithEditor(writing("unused"))), tc.args...)
			if result.Code != 1 || !strings.Contains(result.Stderr, tc.want) {
				t.Errorf("code %d, stderr:\n%s", result.Code, result.Stderr)
			}
		})
	}
}

func TestPreviewIsTrimmedWhenPiped(t *testing.T) {
	t.Parallel()

	result := environment(t).RunCommands(t, build(), "theme", "preview", "nord")
	if result.Code != 0 {
		t.Fatalf("exit code %d: %s", result.Code, result.Stderr)
	}

	for index, line := range strings.Split(result.Stdout, "\n") {
		if strings.HasSuffix(line, " ") {
			t.Fatalf("line %d ends in spaces: %q", index+1, line)
		}
	}

	// The sample table uses the state words of the real tables.
	if !strings.Contains(result.Stdout, "Online") || strings.Contains(result.Stdout, " online ") {
		t.Errorf("the preview does not use the state words of the device table:\n%s", result.Stdout)
	}
}
