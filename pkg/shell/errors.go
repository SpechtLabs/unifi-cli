package shell

import (
	"errors"
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// SyntaxKind tells what is wrong with a line.
type SyntaxKind string

// The kinds of syntax errors.
const (
	// SyntaxInvalid means a word is not understood at its position.
	SyntaxInvalid SyntaxKind = "invalid"

	// SyntaxAmbiguous means an abbreviation matches several keywords.
	SyntaxAmbiguous SyntaxKind = "ambiguous"

	// SyntaxIncomplete means the line ends before the command is complete.
	SyntaxIncomplete SyntaxKind = "incomplete"
)

// SyntaxError reports a line the shell could not parse. It is the cause of
// the humane error Execute returns, so front ends can point at the word.
type SyntaxError struct {
	// Kind tells what is wrong.
	Kind SyntaxKind

	// Line is the line as it was typed.
	Line string

	// Position is the byte offset of the offending word inside the line; the
	// end of the line for an incomplete command.
	Position int

	// Word is the offending word, empty for an incomplete command.
	Word string

	// Candidates lists the keywords an ambiguous abbreviation matches, or
	// the words that can follow an incomplete command.
	Candidates []string

	// Suggestion is the closest keyword to an invalid word, empty when none
	// is close.
	Suggestion string
}

// Error implements error.
func (syntaxError SyntaxError) Error() string {
	switch syntaxError.Kind {
	case SyntaxAmbiguous:
		return fmt.Sprintf("%% Ambiguous command: %q", syntaxError.Word)
	case SyntaxIncomplete:
		return "% Incomplete command."
	case SyntaxInvalid:
	}

	return "% Invalid input detected at '^' marker."
}

// Advice returns the hints that help fixing the line.
func (syntaxError SyntaxError) Advice() []string {
	switch syntaxError.Kind {
	case SyntaxAmbiguous:
		return []string{
			fmt.Sprintf("It could mean: %s.", strings.Join(syntaxError.Candidates, ", ")),
			"Type more letters of the word.",
		}
	case SyntaxIncomplete:
		advice := []string{"Type `?` at the end of the line to list what can follow."}
		if len(syntaxError.Candidates) > 0 {
			advice = append([]string{fmt.Sprintf("Continue with one of: %s.", strings.Join(syntaxError.Candidates, ", "))}, advice...)
		}

		return advice
	case SyntaxInvalid:
	}

	advice := []string{"Type `?` to list what can be entered here."}
	if syntaxError.Suggestion != "" {
		advice = append([]string{fmt.Sprintf("Did you mean `%s`?", syntaxError.Suggestion)}, advice...)
	}

	return advice
}

// humane wraps the syntax error for callers that report errors as
// sentences.
func (syntaxError SyntaxError) humane() humane.Error {
	message := ""

	switch syntaxError.Kind {
	case SyntaxAmbiguous:
		message = fmt.Sprintf("The abbreviation %q is ambiguous.", syntaxError.Word)
	case SyntaxIncomplete:
		message = fmt.Sprintf("The command %q is incomplete.", strings.TrimSpace(syntaxError.Line))
	case SyntaxInvalid:
		message = fmt.Sprintf("The word %q at column %d is not understood here.", syntaxError.Word, syntaxError.Position+1)
	}

	return humane.Wrap(syntaxError, message, syntaxError.Advice()...)
}

// AsSyntaxError extracts the syntax error behind an error returned by
// Execute.
func AsSyntaxError(err error) (SyntaxError, bool) {
	return errors.AsType[SyntaxError](err)
}

// ScriptError reports the line of a script that failed. It is the cause of
// the humane error RunScript returns.
type ScriptError struct {
	// Number is the one-based number of the failing line.
	Number int

	// Line is the failing line. It is empty when the script did not fail
	// at a line but ended in an unfinished state after line Number.
	Line string

	// Cause is the error of the failing line, with its own advice and
	// causes.
	Cause error
}

// Error implements error.
func (scriptError ScriptError) Error() string {
	if scriptError.Line == "" {
		return fmt.Sprintf("after line %d", scriptError.Number)
	}

	return fmt.Sprintf("line %d: %s", scriptError.Number, scriptError.Line)
}

// Unwrap returns the error of the failing line, so that the reason behind
// it and its advice stay reachable.
//
//nolint:golint-sl,nolintlint // humaneerror: Unwrap has the signature errors.Unwrap looks for; golint-sl honors the directive itself, which nolintlint then takes for unused
func (scriptError ScriptError) Unwrap() error {
	return scriptError.Cause
}

// closest returns the keyword a mistyped word was probably meant to be, or
// "" when none is near.
func closest(word string, known []string) string {
	suggestion, found := format.Closest(word, known, format.SuggestDistance)
	if !found {
		return ""
	}

	return suggestion
}
