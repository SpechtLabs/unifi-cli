package support

import (
	"context"

	tea "charm.land/bubbletea/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/prompt"
)

// fallbackHeight is the height questions are laid out for when the
// terminal's height is unknown.
const fallbackHeight = 24

// InputRequest is one question answered by typing.
type InputRequest struct {
	// Title is the question.
	Title string

	// Description explains where the answer comes from, one paragraph per
	// entry.
	Description []string

	// Placeholder is shown while nothing is typed.
	Placeholder string

	// Initial prefills the answer.
	Initial string

	// Secret masks what is typed.
	Secret bool

	// Validate returns what is wrong with an answer, or "" when it is fine.
	Validate func(answer string) string
}

// Choice is one entry of a selection.
type Choice struct {
	// Label names the choice.
	Label string

	// Detail is a short description shown next to the label.
	Detail string
}

// SelectRequest is one question answered by picking from a list.
type SelectRequest struct {
	// Title is the question.
	Title string

	// Description explains the choice, one paragraph per entry.
	Description []string

	// Choices are the entries to pick from.
	Choices []Choice

	// Selected is the index of the entry offered first.
	Selected int
}

// ConfirmRequest is one yes-or-no question.
type ConfirmRequest struct {
	// Title is the question.
	Title string

	// Description explains the consequences, one paragraph per entry.
	Description []string

	// Default is the answer the enter key gives.
	Default bool
}

// Prompter asks the user questions on the terminal. Commands only get one
// when a terminal is attached (see Scope.Prompter), so every prompt has a
// flag that answers it for scripts.
//
// A question the user dismisses fails with a cause of context.Canceled, which
// makes the command exit with the code of an interrupted one.
type Prompter interface {
	// Input asks for a typed answer and returns it trimmed.
	Input(ctx context.Context, request InputRequest) (string, humane.Error)

	// Select asks to pick one of the choices and returns its index.
	Select(ctx context.Context, request SelectRequest) (int, humane.Error)

	// Confirm asks a yes-or-no question.
	Confirm(ctx context.Context, request ConfirmRequest) (bool, humane.Error)
}

// TerminalPrompter is the Prompter that draws its questions on the terminal
// with the scope's theme. Questions go to the diagnostics stream, so that
// stdout stays reserved for the command's result.
type TerminalPrompter struct {
	scope *Scope
}

var _ Prompter = (*TerminalPrompter)(nil)

// NewTerminalPrompter returns the Prompter of a scope's terminal.
func NewTerminalPrompter(scope *Scope) *TerminalPrompter {
	return &TerminalPrompter{scope: scope}
}

// Prompter returns the way to ask the user questions, or nil when no
// terminal is attached and the command must rely on its flags. injected, when
// not nil, takes precedence: tests use it to script the answers.
func (scope *Scope) Prompter(injected Prompter) Prompter {
	if injected != nil {
		return injected
	}

	if !scope.Interactive {
		return nil
	}

	return NewTerminalPrompter(scope)
}

// Input implements Prompter.
func (prompter *TerminalPrompter) Input(ctx context.Context, request InputRequest) (string, humane.Error) {
	final, runErr := prompter.run(ctx, prompt.NewInput(prompter.scope.Theme, prompt.InputOptions{
		Title:       request.Title,
		Description: request.Description,
		Placeholder: request.Placeholder,
		Initial:     request.Initial,
		Secret:      request.Secret,
		Validate:    request.Validate,
	}))
	if runErr != nil {
		return "", runErr
	}

	answered, isInput := final.(prompt.Input)
	if !isInput || answered.Canceled() {
		return "", canceled(request.Title)
	}

	return answered.Value(), nil
}

// Select implements Prompter.
func (prompter *TerminalPrompter) Select(ctx context.Context, request SelectRequest) (int, humane.Error) {
	choices := make([]prompt.Choice, 0, len(request.Choices))
	for _, choice := range request.Choices {
		choices = append(choices, prompt.Choice{Label: choice.Label, Detail: choice.Detail})
	}

	final, runErr := prompter.run(ctx, prompt.NewSelect(prompter.scope.Theme, prompt.SelectOptions{
		Title:       request.Title,
		Description: request.Description,
		Choices:     choices,
		Selected:    request.Selected,
	}))
	if runErr != nil {
		return 0, runErr
	}

	answered, isSelect := final.(prompt.Select)
	if !isSelect || answered.Canceled() {
		return 0, canceled(request.Title)
	}

	return answered.Index(), nil
}

// Confirm implements Prompter.
func (prompter *TerminalPrompter) Confirm(ctx context.Context, request ConfirmRequest) (bool, humane.Error) {
	final, runErr := prompter.run(ctx, prompt.NewConfirm(prompter.scope.Theme, prompt.ConfirmOptions{
		Title:       request.Title,
		Description: request.Description,
		Default:     request.Default,
	}))
	if runErr != nil {
		return false, runErr
	}

	answered, isConfirm := final.(prompt.Confirm)
	if !isConfirm || answered.Canceled() {
		return false, canceled(request.Title)
	}

	return answered.Answer(), nil
}

// run shows one question until it is answered or dismissed.
func (prompter *TerminalPrompter) run(ctx context.Context, model tea.Model) (tea.Model, humane.Error) {
	prompter.scope.StopProgress()

	programOptions := []tea.ProgramOption{
		tea.WithContext(ctx),
		tea.WithInput(prompter.scope.Cmd.InOrStdin()),
		tea.WithOutput(prompter.scope.Cmd.ErrOrStderr()),
	}

	// A width from COLUMNS wins over what the terminal reports, as it does
	// for every other rendering.
	if prompter.scope.Width > 0 {
		programOptions = append(programOptions, tea.WithWindowSize(prompter.scope.Width, max(prompter.scope.Height, fallbackHeight)))
	}

	if environ := prompter.scope.App.Environ(); len(environ) > 0 {
		programOptions = append(programOptions, tea.WithEnvironment(environ))
	}

	final, runErr := tea.NewProgram(model, programOptions...).Run()
	if runErr != nil {
		if ctx.Err() != nil {
			return nil, humane.Wrap(context.Canceled, "The command was interrupted while waiting for an answer.",
				"Run the command again, or answer the question with a flag: see `--help`.")
		}

		return nil, humane.Wrap(runErr, "The question could not be shown on this terminal.",
			"Answer it with a flag instead: run the command with `--help` to list them.")
	}

	return final, nil
}

// canceled is the failure of a question the user dismissed.
func canceled(title string) humane.Error {
	return humane.Wrap(context.Canceled, "The question \""+title+"\" was dismissed, so nothing was changed.",
		"Run the command again, or answer the question with a flag: see `--help`.")
}
