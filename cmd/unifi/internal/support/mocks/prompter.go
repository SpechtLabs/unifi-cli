// Package mocks holds the hand-written mock of support.Prompter.
package mocks

import (
	"context"
	"fmt"
	"sync"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// Prompter answers questions from a script, keyed by the question's title,
// and records what it was asked. A question the script does not cover fails,
// so a test notices every prompt it did not expect.
type Prompter struct {
	mu sync.Mutex

	// Inputs maps a question's title to the answers given to it, in order.
	// The last answer repeats.
	Inputs map[string][]string

	// Selections maps a question's title to the label to pick.
	Selections map[string]string

	// Confirmations maps a question's title to the answer.
	Confirmations map[string]bool

	// InputFunc overrides Input.
	InputFunc func(ctx context.Context, request support.InputRequest) (string, humane.Error)

	// Asked records the title of every question, in order.
	Asked []string

	// Requests records every selection request, for asserting on the
	// choices that were offered.
	Requests []support.SelectRequest
}

var _ support.Prompter = (*Prompter)(nil)

// NewPrompter returns a Prompter with an empty script.
func NewPrompter() *Prompter {
	return &Prompter{Inputs: map[string][]string{}, Selections: map[string]string{}, Confirmations: map[string]bool{}}
}

// Input implements support.Prompter.
func (prompter *Prompter) Input(ctx context.Context, request support.InputRequest) (string, humane.Error) {
	prompter.mu.Lock()
	defer prompter.mu.Unlock()

	prompter.Asked = append(prompter.Asked, request.Title)

	if prompter.InputFunc != nil {
		return prompter.InputFunc(ctx, request)
	}

	answers := prompter.Inputs[request.Title]
	if len(answers) == 0 {
		return "", unexpected(request.Title)
	}

	if len(answers) > 1 {
		prompter.Inputs[request.Title] = answers[1:]
	}

	return answers[0], nil
}

// Select implements support.Prompter.
func (prompter *Prompter) Select(_ context.Context, request support.SelectRequest) (int, humane.Error) {
	prompter.mu.Lock()
	defer prompter.mu.Unlock()

	prompter.Asked = append(prompter.Asked, request.Title)
	prompter.Requests = append(prompter.Requests, request)

	wanted, scripted := prompter.Selections[request.Title]
	if !scripted {
		return 0, unexpected(request.Title)
	}

	for index, choice := range request.Choices {
		if choice.Label == wanted {
			return index, nil
		}
	}

	return 0, humane.New(fmt.Sprintf("The question %q does not offer the choice %q.", request.Title, wanted),
		"Fix the test's script.")
}

// Confirm implements support.Prompter.
func (prompter *Prompter) Confirm(_ context.Context, request support.ConfirmRequest) (bool, humane.Error) {
	prompter.mu.Lock()
	defer prompter.mu.Unlock()

	prompter.Asked = append(prompter.Asked, request.Title)

	answer, scripted := prompter.Confirmations[request.Title]
	if !scripted {
		return false, unexpected(request.Title)
	}

	return answer, nil
}

// unexpected is the failure of a question the script does not cover.
func unexpected(title string) humane.Error {
	return humane.New(fmt.Sprintf("The question %q was not expected.", title), "Add an answer to the test's script.")
}
