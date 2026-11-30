package docs_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/docs"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/prompt"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// build returns the docs subject next to two real commands to document.
func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{
		docs.NewCommand(docs.WithApp(application)),
		prompt.NewCommand(prompt.WithApp(application)),
		completion.NewCommand(completion.WithApp(application)),
	}
}

// read returns the generated files of a directory by name.
func read(t *testing.T, dir string) map[string]string {
	t.Helper()

	entries, listErr := os.ReadDir(dir)
	if listErr != nil {
		t.Fatalf("list %s: %v", dir, listErr)
	}

	files := map[string]string{}

	for _, entry := range entries {
		data, readErr := os.ReadFile(filepath.Join(dir, entry.Name()))
		if readErr != nil {
			t.Fatalf("read %s: %v", entry.Name(), readErr)
		}

		files[entry.Name()] = string(data)
	}

	return files
}

func TestGenerate(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	dir := filepath.Join(t.TempDir(), "reference", "cli")

	result := env.RunCommands(t, build, "docs", "generate", "--dir", dir)
	if result.Code != 0 {
		t.Fatalf("exit code = %d, stderr: %s", result.Code, result.Stderr)
	}

	if !strings.Contains(result.Stdout, "Wrote 3 pages of CLI reference to "+dir) {
		t.Errorf("stdout = %q, want it to report the pages written", result.Stdout)
	}

	files := read(t, dir)

	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}

	slices.Sort(names)

	if got, want := strings.Join(names, " "), "README.md completion.md prompt.md"; got != want {
		t.Fatalf("generated files = %q, want %q (the hidden docs command gets no page)", got, want)
	}

	cases := []struct {
		name string
		file string
		want []string
		not  []string
	}{
		{
			name: "index lists the commands by group and the global flags",
			file: "README.md",
			want: []string{
				"---\ntitle: CLI reference\n---\n",
				"## Contexts and CLI\n",
				"- [`unifi completion`](completion.md): Print the shell completion script\n",
				"- [`unifi prompt`](prompt.md): Show the current context in your shell prompt\n",
				"## Global flags\n",
				"| `--context <string>` | context to use instead of the current one |",
				"| `-o`, `--output <string>` |",
			},
			not: []string{"docs.md", "help.md", "unifi docs`]"},
		},
		{
			name: "a subject page covers its subcommands",
			file: "prompt.md",
			want: []string{
				"---\ntitle: unifi prompt\n---\n",
				"**Usage**\n\n```text\nunifi prompt [flags]\n```\n",
				"## Commands\n\n- [`unifi prompt init`](#unifi-prompt-init): ",
				"## unifi prompt init\n",
				"## unifi prompt show\n",
				"**Examples**\n\n```sh\nunifi prompt show\n",
				"| `--format <string>` | segment template, such as '{context} · {site}' |",
				"| `--check` |",
				"## Global flags\n",
			},
		},
		{
			name: "help text becomes code blocks, not indented prose",
			file: "completion.md",
			want: []string{
				"**Usage**\n\n```text\nunifi completion <bash|zsh|fish|powershell>\n```\n",
				"Fish:\n\n```text\n# this session\nunifi completion fish | source\n",
				"Zsh (needs `autoload -U compinit; compinit` in ~/.zshrc):\n",
			},
			not: []string{"\n  unifi completion"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			content := files[tc.file]

			for _, want := range tc.want {
				if !strings.Contains(content, want) {
					t.Errorf("%s does not contain %q:\n%s", tc.file, want, content)
				}
			}

			for _, not := range tc.not {
				if strings.Contains(content, not) {
					t.Errorf("%s contains %q:\n%s", tc.file, not, content)
				}
			}
		})
	}
}

func TestGenerateIsDeterministic(t *testing.T) {
	t.Parallel()

	first, second := t.TempDir(), t.TempDir()

	for _, dir := range []string{first, second, first} {
		if result := clitest.New(t).RunCommands(t, build, "docs", "generate", "--dir", dir); result.Code != 0 {
			t.Fatalf("exit code = %d, stderr: %s", result.Code, result.Stderr)
		}
	}

	firstFiles, secondFiles := read(t, first), read(t, second)
	if len(firstFiles) != len(secondFiles) {
		t.Fatalf("runs wrote %d and %d files", len(firstFiles), len(secondFiles))
	}

	for name, content := range firstFiles {
		if secondFiles[name] != content {
			t.Errorf("%s differs between two runs", name)
		}
	}
}

func TestGenerateErrors(t *testing.T) {
	t.Parallel()

	blocked := filepath.Join(t.TempDir(), "file")
	if writeErr := os.WriteFile(blocked, []byte("x"), 0o600); writeErr != nil {
		t.Fatalf("prepare: %v", writeErr)
	}

	cases := []struct {
		name       string
		args       []string
		wantStdout string
		wantStderr []string
	}{
		{
			name:       "missing directory flag",
			args:       []string{"docs", "generate"},
			wantStderr: []string{"No output directory was given.", "--dir docs/reference/cli"},
		},
		{
			name:       "directory given as an argument",
			args:       []string{"docs", "generate", "out"},
			wantStderr: []string{"takes no arguments", "--dir out"},
		},
		{
			name:       "directory cannot be created",
			args:       []string{"docs", "generate", "--dir", filepath.Join(blocked, "sub")},
			wantStderr: []string{"The directory", "Pass another directory with `--dir`."},
		},
		{
			name:       "bare docs shows help instead of failing silently",
			args:       []string{"docs", "bogus"},
			wantStderr: []string{`"bogus" is not a command of`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := clitest.New(t).RunCommands(t, build, tc.args...)

			if result.Code != 1 {
				t.Errorf("exit code = %d, want 1", result.Code)
			}

			for _, want := range tc.wantStderr {
				if !strings.Contains(result.Stderr, want) {
					t.Errorf("stderr = %q, want it to contain %q", result.Stderr, want)
				}
			}
		})
	}
}

func TestGenerateStructuredOutput(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	result := clitest.New(t).RunCommands(t, build, "docs", "generate", "--dir", dir, "--output", "yaml")
	if result.Code != 0 {
		t.Fatalf("exit code = %d, stderr: %s", result.Code, result.Stderr)
	}

	want := "dir: " + dir + "\nfiles:\n  - README.md\n  - completion.md\n  - prompt.md\n"
	if result.Stdout != want {
		t.Errorf("stdout = %q, want %q", result.Stdout, want)
	}
}
