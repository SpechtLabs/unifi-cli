// Package resourcetest holds the scenario runner the tests of the resource
// subjects share: a scenario is a list of commands run against one mock
// controller, each with what it must print.
package resourcetest

import (
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
)

// Step is one command of a scenario and what it must print.
type Step struct {
	// Args is the command line after `unifi`.
	Args []string

	// Stdin is fed to the command's standard input.
	Stdin string

	// WantCode is the expected exit code.
	WantCode int

	// WantStdout lists texts standard output must contain.
	WantStdout []string

	// WantStderr lists texts standard error must contain.
	WantStderr []string

	// NotStdout lists texts standard output must not contain.
	NotStdout []string
}

// Run executes the steps in order against env and fails the test on the
// first unexpected exit code; unexpected output is reported per step.
func Run(t *testing.T, env *clitest.Env, build clitest.Build, steps ...Step) {
	t.Helper()

	for _, step := range steps {
		command := "unifi " + strings.Join(step.Args, " ")
		env.Stdin = step.Stdin

		result := env.RunCommands(t, build, step.Args...)
		if result.Code != step.WantCode {
			t.Fatalf("`%s` exited with %d, want %d\nstdout: %s\nstderr: %s", command, result.Code, step.WantCode, result.Stdout, result.Stderr)
		}

		expect(t, command, "stdout", result.Stdout, step.WantStdout, true)
		expect(t, command, "stderr", result.Stderr, step.WantStderr, true)
		expect(t, command, "stdout", result.Stdout, step.NotStdout, false)
	}
}

// expect reports every text whose presence in output differs from wanted.
func expect(t *testing.T, command, stream, output string, texts []string, wanted bool) {
	t.Helper()

	for _, text := range texts {
		if strings.Contains(output, text) == wanted {
			continue
		}

		if wanted {
			t.Errorf("`%s`: %s lacks %q:\n%s", command, stream, text, output)
			continue
		}

		t.Errorf("`%s`: %s must not contain %q:\n%s", command, stream, text, output)
	}
}
