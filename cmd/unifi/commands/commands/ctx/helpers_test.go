package ctx_test

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/ctx"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/config"
)

// run executes `unifi ctx <args>` in an environment.
func run(t *testing.T, env *clitest.Env, args ...string) clitest.Result {
	t.Helper()

	return runWith(t, env, nil, args...)
}

// runWith is run with scripted answers to the verbs' questions.
func runWith(t *testing.T, env *clitest.Env, prompter support.Prompter, args ...string) clitest.Result {
	t.Helper()

	return env.RunCommands(t, func(application *app.App) []*cobra.Command {
		options := []ctx.Option{ctx.WithApp(application)}
		if prompter != nil {
			options = append(options, ctx.WithPrompter(prompter))
		}

		return []*cobra.Command{ctx.NewCommand(options...)}
	}, append([]string{"ctx"}, args...)...)
}

// stored returns the configuration an environment holds.
func stored(t *testing.T, env *clitest.Env) config.File {
	t.Helper()

	file, loadErr := env.Config.Load(t.Context())
	if loadErr != nil {
		t.Fatalf("load config: %v", loadErr)
	}

	return file
}

// flat joins wrapped output into one line, so assertions do not depend on
// where a message wraps.
func flat(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// assertContains fails when text lacks one of the fragments.
func assertContains(t *testing.T, text string, fragments ...string) {
	t.Helper()

	for _, fragment := range fragments {
		if !strings.Contains(flat(text), fragment) {
			t.Errorf("output lacks %q:\n%s", fragment, text)
		}
	}
}
