package support_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

// The bytes a terminal sends for the keys the tests press.
const (
	keyEnter  = "\r"
	keyDown   = "\x1b[B"
	keyEscape = "\x1b"
)

// prompter returns a terminal prompter that reads the given keystrokes and
// draws to the returned buffer.
func prompter(t *testing.T, keys string) (*support.TerminalPrompter, *bytes.Buffer) {
	t.Helper()

	screen := &bytes.Buffer{}

	cmd := &cobra.Command{Use: "test"}
	support.AddGlobalFlags(cmd)
	cmd.SetContext(t.Context())
	cmd.SetIn(strings.NewReader(keys))
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(screen)

	env := clitest.New(t)
	env.Environment["COLUMNS"] = "80"
	env.Environment["LINES"] = "24"

	scope, scopeErr := support.Begin(cmd, env.App())
	if scopeErr != nil {
		t.Fatalf("begin scope: %v", scopeErr)
	}

	return support.NewTerminalPrompter(scope), screen
}

func TestTerminalPrompter(t *testing.T) {
	t.Parallel()

	t.Run("input returns what was typed and never draws a secret", func(t *testing.T) {
		t.Parallel()

		terminal, screen := prompter(t, "s3cret"+keyEnter)

		answer, askErr := terminal.Input(t.Context(), support.InputRequest{Title: "API key", Secret: true})
		if askErr != nil || answer != "s3cret" {
			t.Fatalf("answer %q, error %v", answer, askErr)
		}

		if strings.Contains(screen.String(), "s3cret") || !strings.Contains(screen.String(), "API key") {
			t.Errorf("the screen leaks the secret or lacks the question:\n%q", screen.String())
		}
	})

	t.Run("select returns the index under the cursor", func(t *testing.T) {
		t.Parallel()

		terminal, _ := prompter(t, keyDown+keyEnter)

		chosen, askErr := terminal.Select(t.Context(), support.SelectRequest{
			Title:   "Which console?",
			Choices: []support.Choice{{Label: "one"}, {Label: "two"}, {Label: "three"}},
		})
		if askErr != nil || chosen != 1 {
			t.Fatalf("chosen %d, error %v", chosen, askErr)
		}
	})

	t.Run("confirm returns the answer", func(t *testing.T) {
		t.Parallel()

		terminal, _ := prompter(t, "y")

		answer, askErr := terminal.Confirm(t.Context(), support.ConfirmRequest{Title: "Continue?"})
		if askErr != nil || !answer {
			t.Fatalf("answer %t, error %v", answer, askErr)
		}
	})

	t.Run("a dismissed question is a cancellation", func(t *testing.T) {
		t.Parallel()

		terminal, _ := prompter(t, "q")

		_, askErr := terminal.Select(t.Context(), support.SelectRequest{Title: "Which console?", Choices: []support.Choice{{Label: "one"}}})
		if askErr == nil || !errors.Is(askErr, context.Canceled) {
			t.Fatalf("error = %v, want a cancellation", askErr)
		}

		if len(askErr.Advice()) == 0 {
			t.Errorf("the cancellation carries no advice")
		}
	})
}

func TestScopePrompter(t *testing.T) {
	t.Parallel()

	terminal, _ := prompter(t, "")

	cmd := &cobra.Command{Use: "test"}
	support.AddGlobalFlags(cmd)
	cmd.SetContext(t.Context())
	cmd.SetIn(strings.NewReader(""))
	cmd.SetOut(&bytes.Buffer{})

	scope, scopeErr := support.Begin(cmd, clitest.New(t).App())
	if scopeErr != nil {
		t.Fatalf("begin scope: %v", scopeErr)
	}

	if scope.Prompter(nil) != nil {
		t.Errorf("a scope without a terminal offered a prompter")
	}

	if scope.Prompter(terminal) != support.Prompter(terminal) {
		t.Errorf("the injected prompter was not used")
	}
}
