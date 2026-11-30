package shell_test

import (
	"strings"
	"testing"

	humane "github.com/sierrasoftworks/humane-errors-go"

	unifimocks "github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/shell"
	"github.com/spechtlabs/unifi-cli/pkg/shell/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/shell/plain"
)

// newShell returns a shell on the mock backend with a fixed clock.
func newShell(t *testing.T, options ...shell.Option) (*shell.Shell, *mocks.Backend) {
	t.Helper()

	backend := mocks.NewBackend()
	options = append([]shell.Option{
		shell.WithRenderer(plain.Renderer{}), shell.WithClock(unifimocks.ReferenceTime), shell.WithVersion("1.2.3"),
	}, options...)

	return shell.New(backend, options...), backend
}

// run executes lines and fails the test when one of them fails. It returns
// the result of the last line.
func run(t *testing.T, engine *shell.Shell, lines ...string) shell.Result {
	t.Helper()

	var last shell.Result

	for _, line := range lines {
		last = engine.Execute(t.Context(), line)
		if last.Err != nil {
			t.Fatalf("line %q failed: %v\n%s", line, last.Err, last.Problem)
		}
	}

	return last
}

// calls returns the recorded calls of one method.
func calls(backend *mocks.Backend, method string) []unifimocks.Call {
	matching := []unifimocks.Call{}

	for _, call := range backend.Controller.Calls() {
		if call.Method == method {
			matching = append(matching, call)
		}
	}

	return matching
}

// assertContains fails when text lacks one of the wanted parts.
func assertContains(t *testing.T, text string, wanted ...string) {
	t.Helper()

	for _, want := range wanted {
		if !strings.Contains(text, want) {
			t.Errorf("output lacks %q:\n%s", want, text)
		}
	}
}

// assertLacks fails when text holds one of the unwanted parts.
func assertLacks(t *testing.T, text string, unwanted ...string) {
	t.Helper()

	for _, part := range unwanted {
		if strings.Contains(text, part) {
			t.Errorf("output holds %q:\n%s", part, text)
		}
	}
}

// failure returns a controller error for tests.
func failure(message string) humane.Error {
	return humane.New(message, "Try again later.")
}

// hasStaged reports whether the prompt marks staged changes.
func hasStaged(engine *shell.Shell) bool {
	return strings.HasSuffix(engine.Prompt().Mode, "*")
}
