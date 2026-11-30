package support

import (
	"bufio"
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
)

// Confirm asks before a disruptive action. It returns nil when the user
// agreed or passed --yes. Without a terminal and without --yes it refuses,
// so scripts never hang on a prompt and never act by accident.
func (scope *Scope) Confirm(question string) humane.Error {
	if yes, _ := scope.Cmd.Flags().GetBool(FlagYes); yes {
		return nil
	}

	if !scope.Interactive {
		return humane.New("This action needs confirmation, and no terminal is attached to ask.",
			"Pass `--yes` to confirm.")
	}

	scope.Note(notice.Warning(scope.Theme, question+" [y/N]").Render(scope.Width))

	answer, readErr := bufio.NewReader(scope.Cmd.InOrStdin()).ReadString('\n')
	if readErr != nil && answer == "" {
		return humane.Wrap(readErr, "The answer could not be read.", "Pass `--yes` to confirm without a prompt.")
	}

	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return nil
	}

	return humane.New("The action was not confirmed, so nothing was changed.",
		"Run the command again and answer `y`, or pass `--yes`.")
}

// Success reports a completed action. Human-readable output gets a notice
// with optional hints; structured output gets value encoded and nothing
// else.
func (scope *Scope) Success(value any, message string, hints ...string) humane.Error {
	return scope.Emit(value, func() string {
		return notice.Success(scope.Theme, message, hints...).Render(scope.Width)
	})
}

// Result is the structured form of a completed action, for commands that
// have nothing richer to return.
type Result struct {
	// Status is "ok".
	Status string `json:"status" yaml:"status"`

	// Message describes what was done.
	Message string `json:"message" yaml:"message"`
}

// Done reports a completed action whose structured form is just a status.
func (scope *Scope) Done(format string, arguments ...any) humane.Error {
	message := fmt.Sprintf(format, arguments...)

	return scope.Success(Result{Status: "ok", Message: message}, message)
}
