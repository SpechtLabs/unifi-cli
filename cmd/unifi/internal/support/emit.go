package support

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/output"
)

// Wide reports whether the wide table layout was requested.
func (scope *Scope) Wide() bool {
	return scope.Format == output.Wide
}

// Structured reports whether machine-readable output was requested.
func (scope *Scope) Structured() bool {
	return scope.Format.Structured()
}

// Emit writes a result. With --output json or yaml it encodes value and
// nothing else; otherwise it prints what render returns. render is only
// called for human-readable output.
func (scope *Scope) Emit(value any, render func() string) humane.Error {
	scope.StopProgress()

	switch scope.Format {
	case output.JSON:
		return output.WriteJSON(scope.Cmd.OutOrStdout(), value)
	case output.YAML:
		return output.WriteYAML(scope.Cmd.OutOrStdout(), value)
	case output.Text, output.Wide:
	}

	return scope.Print(render())
}

// Print writes a rendered block followed by a newline to the result stream.
func (scope *Scope) Print(rendered string) humane.Error {
	if rendered == "" {
		return nil
	}

	scope.StopProgress()

	if _, writeErr := fmt.Fprintln(scope.out, rendered); writeErr != nil {
		return humane.Wrap(writeErr, "The output could not be written.",
			"Check that the terminal or the pipe the command writes to is still open.")
	}

	return nil
}

// Note writes a rendered block to the diagnostics stream. Use it for hints
// and progress that must not end up in piped output.
func (scope *Scope) Note(rendered string) {
	if rendered == "" {
		return
	}

	scope.StopProgress()

	_, _ = fmt.Fprintln(scope.errOut, rendered)
}
