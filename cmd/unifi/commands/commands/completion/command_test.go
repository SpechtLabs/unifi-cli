package completion_test

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// build returns the commands under test.
func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{completion.NewCommand(completion.WithApp(application))}
}

func TestCompletion(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		wantStdout []string
		wantCode   int
		wantStderr []string
	}{
		{name: "bash", args: []string{"completion", "bash"}, wantStdout: []string{"# bash completion V2 for unifi", "__start_unifi"}},
		{name: "zsh", args: []string{"completion", "zsh"}, wantStdout: []string{"#compdef unifi", "_unifi"}},
		{name: "fish", args: []string{"completion", "fish"}, wantStdout: []string{"# fish completion for unifi", "complete -c unifi"}},
		{name: "powershell", args: []string{"completion", "powershell"}, wantStdout: []string{"Register-ArgumentCompleter", "'unifi'"}},
		{name: "pwsh alias", args: []string{"completion", "pwsh"}, wantStdout: []string{"Register-ArgumentCompleter"}},
		{name: "shell names ignore case", args: []string{"completion", "ZSH"}, wantStdout: []string{"#compdef unifi"}},
		{
			name:       "unknown shell",
			args:       []string{"completion", "tcsh"},
			wantCode:   1,
			wantStderr: []string{`There is no completion script for the shell "tcsh".`, "bash, zsh, fish, powershell"},
		},
		{
			name:       "missing shell",
			args:       []string{"completion"},
			wantCode:   1,
			wantStderr: []string{"<shell>", "--help"},
		},
		{
			name:       "help shows how to install",
			args:       []string{"completion", "--help"},
			wantStdout: []string{"source <(unifi completion zsh)", "~/.config/fish/completions/unifi.fish", "$PROFILE", "bash_completion.d"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := clitest.New(t).RunCommands(t, build, tc.args...)

			if result.Code != tc.wantCode {
				t.Errorf("exit code = %d, want %d (stderr: %s)", result.Code, tc.wantCode, result.Stderr)
			}

			for _, want := range tc.wantStdout {
				if !strings.Contains(result.Stdout, want) {
					t.Errorf("stdout does not contain %q:\n%s", want, result.Stdout)
				}
			}

			if tc.wantCode != 0 && result.Stdout != "" {
				t.Errorf("stdout = %q, want it empty on failure", result.Stdout)
			}

			for _, want := range tc.wantStderr {
				if !strings.Contains(result.Stderr, want) {
					t.Errorf("stderr = %q, want it to contain %q", result.Stderr, want)
				}
			}
		})
	}
}

// TestCompletionCompletesItsShells drives cobra's hidden completion entry
// point the way a shell does.
func TestCompletionCompletesItsShells(t *testing.T) {
	t.Parallel()

	result := clitest.New(t).RunCommands(t, build, "__complete", "completion", "")

	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		if !strings.Contains(result.Stdout, shell+"\t") {
			t.Errorf("completion candidates do not offer %q:\n%s", shell, result.Stdout)
		}
	}
}
