//go:build e2e

package e2e_test

import (
	"fmt"

	"github.com/onsi/gomega/types"
)

// succeed matches a run that exited 0.
func succeed() types.GomegaMatcher {
	return &exitMatcher{want: 0}
}

// exitWith matches a run that exited with the given code.
func exitWith(code int) types.GomegaMatcher {
	return &exitMatcher{want: code}
}

// exitMatcher compares the exit code of a result and shows both streams
// when it differs, because the streams say why.
type exitMatcher struct {
	want int
}

var _ types.GomegaMatcher = (*exitMatcher)(nil)

// Match implements types.GomegaMatcher.
func (matcher *exitMatcher) Match(actual any) (bool, error) {
	outcome, isResult := actual.(result)
	if !isResult {
		return false, fmt.Errorf("exit code matchers expect a result, got %T", actual)
	}

	return outcome.code == matcher.want, nil
}

// FailureMessage implements types.GomegaMatcher.
func (matcher *exitMatcher) FailureMessage(actual any) string {
	return matcher.message(actual, "to exit with")
}

// NegatedFailureMessage implements types.GomegaMatcher.
func (matcher *exitMatcher) NegatedFailureMessage(actual any) string {
	return matcher.message(actual, "not to exit with")
}

func (matcher *exitMatcher) message(actual any, verb string) string {
	outcome, _ := actual.(result)

	return fmt.Sprintf("Expected the command %s code %d, but it exited with %d.\nstdout:\n%s\nstderr:\n%s",
		verb, matcher.want, outcome.code, outcome.stdout, outcome.stderr)
}
