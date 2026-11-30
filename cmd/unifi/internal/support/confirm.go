package support

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
)

// Confirm asks before a disruptive action. It returns nil when the user
// agreed or passed --yes. Without a terminal and without --yes it refuses,
// so scripts never hang on a prompt and never act by accident.
//
// On a terminal the question is asked like every other one: a single key
// answers it, and Ctrl-C or Esc aborts the command at once with the exit
// code of an interrupted one, instead of waiting for a line to be entered.
func (scope *Scope) Confirm(question string) humane.Error {
	return scope.ConfirmWith(nil, question)
}

// ConfirmWith is Confirm with the questions asked through prompter when it
// is not nil, which is how commands that were given a Prompter, and tests,
// confirm.
func (scope *Scope) ConfirmWith(prompter Prompter, question string) humane.Error {
	if yes, _ := scope.Cmd.Flags().GetBool(FlagYes); yes {
		return nil
	}

	asker := scope.Prompter(prompter)
	if asker == nil {
		return humane.New("This action needs confirmation, and no terminal is attached to ask.",
			"Pass `--yes` to confirm.")
	}

	confirmed, askErr := asker.Confirm(scope.Context(), ConfirmRequest{Title: question})
	if askErr != nil {
		return askErr
	}

	if !confirmed {
		return humane.New("The action was not confirmed, so nothing was changed.",
			"Run the command again and answer `y`, or pass `--yes`.")
	}

	return nil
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
