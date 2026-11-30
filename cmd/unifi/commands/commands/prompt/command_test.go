package prompt_test

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/prompt"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	credentialmocks "github.com/spechtlabs/unifi-cli/pkg/credential/mocks"
)

// build returns the commands under test.
func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{prompt.NewCommand(prompt.WithApp(application))}
}

func TestPromptShow(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		prepare    func(env *clitest.Env)
		args       []string
		wantStdout string
		wantCode   int
		wantStderr []string
	}{
		{name: "bare prompt prints the current context", args: []string{"prompt"}, wantStdout: "home\n"},
		{name: "show is the same command", args: []string{"prompt", "show"}, wantStdout: "home\n"},
		{
			name:       "format flag",
			args:       []string{"prompt", "--format", "{context} · {site}"},
			wantStdout: "home · Default\n",
		},
		{
			name:       "every placeholder",
			args:       []string{"prompt", "show", "--format", "{account}@{controller}/{site} ({context})"},
			wantStdout: "local@udm/Default (home)\n",
		},
		{
			name:       "context flag selects another context",
			args:       []string{"prompt", "--context", clitest.ContextLake, "--format", "{context}:{site}"},
			wantStdout: "lake:Lake House\n",
		},
		{
			name:       "site flag overrides the site",
			args:       []string{"prompt", "--site", "Lake House", "--format", "{context}:{site}"},
			wantStdout: "home:Lake House\n",
		},
		{
			name: "configured format",
			prepare: func(env *clitest.Env) {
				env.Config.File.Preferences.Prompt.Format = "{context}@{controller}"
			},
			args:       []string{"prompt"},
			wantStdout: "home@udm\n",
		},
		{
			name: "format flag wins over the configured format",
			prepare: func(env *clitest.Env) {
				env.Config.File.Preferences.Prompt.Format = "{context}@{controller}"
			},
			args:       []string{"prompt", "--format", "{site}"},
			wantStdout: "Default\n",
		},
		{
			name: "dangling separator of an empty site is trimmed",
			prepare: func(env *clitest.Env) {
				env.Config.File.SetContext(config.Context{Name: clitest.ContextHome, Account: "local", Controller: "udm"})
			},
			args:       []string{"prompt", "--format", "{context} · {site}"},
			wantStdout: "home\n",
		},
		{
			name: "a context with a missing account still has a segment",
			prepare: func(env *clitest.Env) {
				env.Config.File.SetContext(config.Context{Name: clitest.ContextHome, Account: "gone", Controller: "udm", Site: "Default"})
			},
			args:       []string{"prompt", "--format", "{account}@{context}"},
			wantStdout: "gone@home\n",
		},
		{
			name:    "no context prints nothing and succeeds",
			prepare: func(env *clitest.Env) { env.Config.File.CurrentContext = "" },
			args:    []string{"prompt"},
		},
		{
			name: "unknown context prints nothing and succeeds",
			args: []string{"prompt", "--context", "nope"},
		},
		{name: "check succeeds silently with a context", args: []string{"prompt", "--check"}},
		{
			name:     "check fails silently without a context",
			prepare:  func(env *clitest.Env) { env.Config.File.CurrentContext = "" },
			args:     []string{"prompt", "--check"},
			wantCode: 1,
		},
		{
			name:     "check fails silently for an unknown context",
			args:     []string{"prompt", "show", "--check", "--context", "nope"},
			wantCode: 1,
		},
		{
			name: "json output",
			args: []string{"prompt", "--output", "json", "--format", "{context}/{site}"},
			wantStdout: "{\n  \"context\": \"home\",\n  \"site\": \"Default\",\n  \"controller\": \"udm\",\n" +
				"  \"account\": \"local\",\n  \"segment\": \"home/Default\"\n}\n",
		},
		{
			name:       "a mistyped verb is an error with a suggestion",
			args:       []string{"prompt", "shwo"},
			wantCode:   1,
			wantStderr: []string{`"shwo" is not a command of`, "unifi prompt show"},
		},
		{
			name:       "show takes no arguments",
			args:       []string{"prompt", "show", "extra"},
			wantCode:   1,
			wantStderr: []string{"takes no arguments", "--context"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			if tc.prepare != nil {
				tc.prepare(env)
			}

			result := env.RunCommands(t, build, tc.args...)

			if result.Code != tc.wantCode {
				t.Errorf("exit code = %d, want %d (stderr: %s)", result.Code, tc.wantCode, result.Stderr)
			}

			if result.Stdout != tc.wantStdout {
				t.Errorf("stdout = %q, want %q", result.Stdout, tc.wantStdout)
			}

			if len(tc.wantStderr) == 0 && result.Stderr != "" {
				t.Errorf("stderr = %q, want it empty", result.Stderr)
			}

			for _, want := range tc.wantStderr {
				if !strings.Contains(result.Stderr, want) {
					t.Errorf("stderr = %q, want it to contain %q", result.Stderr, want)
				}
			}
		})
	}
}

// TestPromptIsOffline proves the segment comes from the configuration alone:
// the controller is unreachable, no secret is stored, the theme does not
// exist, and the secret store is never asked. Connecting would need a secret
// first, so an untouched store also means no controller was contacted.
func TestPromptIsOffline(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)
	env.Credentials = credentialmocks.NewStore("memory")
	env.Config.File.SetController(config.Controller{Name: "udm", Address: "https://127.0.0.1:1"})
	env.Config.File.Preferences.Theme = "does-not-exist"

	for _, args := range [][]string{
		{"prompt", "--format", "{context} · {site}"},
		{"prompt", "show", "--context", clitest.ContextCloud},
		{"prompt", "--check"},
	} {
		result := env.RunCommands(t, build, args...)
		if result.Code != 0 || result.Stderr != "" {
			t.Errorf("unifi %s: exit code %d, stderr %q; want success", strings.Join(args, " "), result.Code, result.Stderr)
		}
	}

	if calls := env.Credentials.Calls(); len(calls) != 0 {
		t.Errorf("the secret store was asked %d time(s), want none: %+v", len(calls), calls)
	}

	if saves := len(env.Config.Saves); saves != 0 {
		t.Errorf("the configuration was saved %d time(s), want none", saves)
	}
}

func TestPromptInit(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		wantStdout []string
		wantCode   int
		wantStderr []string
	}{
		{name: "starship", args: []string{"prompt", "init", "starship"}, wantStdout: []string{"[custom.unifi]", `when = "unifi prompt --check"`}},
		{name: "oh-my-posh", args: []string{"prompt", "init", "oh-my-posh"}, wantStdout: []string{"type: command", "command: unifi prompt"}},
		{name: "oh-my-posh alias", args: []string{"prompt", "init", "omp"}, wantStdout: []string{"type: command"}},
		{name: "zsh", args: []string{"prompt", "init", "zsh"}, wantStdout: []string{"RPROMPT=", "unifi prompt"}},
		{name: "bash", args: []string{"prompt", "init", "bash"}, wantStdout: []string{"PS1=", "unifi prompt"}},
		{name: "fish prints a function to call, not a prompt to overwrite", args: []string{"prompt", "init", "fish"}, wantStdout: []string{"function unifi_prompt_segment", "Call it from", "~/.config/fish/config.fish"}},
		{name: "powershell", args: []string{"prompt", "init", "powershell"}, wantStdout: []string{"function prompt"}},
		{
			name:       "unknown target",
			args:       []string{"prompt", "init", "tcsh"},
			wantCode:   1,
			wantStderr: []string{`There is no prompt integration for "tcsh".`, "starship, oh-my-posh, zsh, bash, fish, powershell"},
		},
		{
			name:       "missing target",
			args:       []string{"prompt", "init"},
			wantCode:   1,
			wantStderr: []string{"<target>", "--help", "Choose one of: starship, oh-my-posh, zsh, bash, fish, powershell."},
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
					t.Errorf("stdout = %q, want it to contain %q", result.Stdout, want)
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

func TestPromptFormatIsChecked(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		args       []string
		format     string
		wantCode   int
		wantStdout string
		wantStderr []string
	}{
		{name: "known placeholders", args: []string{"prompt", "--format", "{account}@{controller}/{site} [{context}]"}, wantStdout: "local@udm/Default [home]\n"},
		{name: "text without placeholders", args: []string{"prompt", "--format", "unifi"}, wantStdout: "unifi\n"},
		{name: "an unclosed brace is text", args: []string{"prompt", "--format", "{context} {"}, wantStdout: "home {\n"},
		{
			name: "an unknown placeholder is rejected with the list", args: []string{"prompt", "--format", "{context} {bogus}"}, wantCode: 1,
			wantStderr: []string{`"{bogus}" is not a placeholder`, "{context}, {site}, {controller}, {account}"},
		},
		{name: "show checks it too", args: []string{"prompt", "show", "--format", "{sight}"}, wantCode: 1, wantStderr: []string{`"{sight}" is not a placeholder`}},
		{
			// The prompt runs on every shell prompt: a typo in the
			// configuration must not print an error there.
			name: "a configured format is never rejected", args: []string{"prompt"}, format: "{context} {bogus}", wantStdout: "home {bogus}\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			if tc.format != "" {
				env.Config.File.Preferences.Prompt.Format = tc.format
			}

			result := env.RunCommands(t, build, tc.args...)
			if result.Code != tc.wantCode || (tc.wantStdout != "" && result.Stdout != tc.wantStdout) {
				t.Fatalf("code %d, stdout %q; want %d, %q\n%s", result.Code, result.Stdout, tc.wantCode, tc.wantStdout, result.Stderr)
			}

			for _, want := range tc.wantStderr {
				if !strings.Contains(result.Stderr, want) {
					t.Errorf("stderr lacks %q:\n%s", want, result.Stderr)
				}
			}
		})
	}
}
