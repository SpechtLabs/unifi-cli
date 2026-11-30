package filter

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	filtrs "github.com/spechtlabs/filtrs-go"
)

// SyntaxError reports a filter expression that Parse could not understand.
type SyntaxError struct {
	// Expression is the whole expression as the user typed it.
	Expression string

	// Problem says what is wrong with the expression and where, as filt-rs
	// words it.
	Problem string

	// Advice lists filt-rs's suggestions for fixing the expression.
	Advice []string
}

// Error implements error.
func (syntaxError SyntaxError) Error() string {
	return syntaxError.Problem
}

// UnknownFieldError reports a filter term that names a field the filtered
// records do not have.
type UnknownFieldError struct {
	// Field is the unknown field as the user typed it.
	Field string

	// Suggestion is the closest known field, empty when none is close.
	Suggestion string

	// Known lists the fields that can be filtered on, sorted.
	Known []string
}

// Error implements error.
func (unknownFieldError UnknownFieldError) Error() string {
	return fmt.Sprintf("Unknown filter field %q.", unknownFieldError.Field)
}

// ReferenceURL is the documentation of the filter language.
const ReferenceURL = "https://unifi-cli.specht-labs.de/reference/filters"

// rustOnlyAdvice starts the part of a filt-rs suggestion that speaks to the
// Rust programmer embedding it rather than to the person writing the filter.
const rustOnlyAdvice = ", or register your own"

// The markers of filt-rs's error text: the problem ends in userErrorSuffix,
// then adviceHeading introduces one adviceBullet line per suggestion.
const (
	userErrorSuffix = " (User error)"
	adviceHeading   = "To try and fix this, you can:"
	adviceBullet    = " - "
)

// syntaxError turns a filt-rs parse error into a humane error whose problem
// and advice are filt-rs's own.
func syntaxError(expression string, parseErr error) humane.Error {
	cause := splitMessage(expression, parseErr)

	advice := append(slices.Clone(cause.Advice), "See "+ReferenceURL+" for the filter language.")

	return humane.Wrap(cause, fmt.Sprintf("The filter `%s` is not valid: %s", expression, cause.Problem), advice...)
}

// splitMessage reads filt-rs's error text into its problem and its advice.
// Text in another shape becomes the problem as a whole.
func splitMessage(expression string, parseErr error) SyntaxError {
	message := parseErr.Error()

	if filtrsErr, isFiltrs := errors.AsType[*filtrs.Error](parseErr); isFiltrs {
		message = filtrsErr.Message
	}

	problem, rest, _ := strings.Cut(message, "\n\n"+adviceHeading)
	problem = strings.TrimSpace(strings.TrimPrefix(strings.TrimSuffix(strings.TrimSpace(problem), userErrorSuffix), "Oops! "))

	advice := []string{}

	for line := range strings.SplitSeq(rest, "\n") {
		suggestion, isBullet := strings.CutPrefix(line, adviceBullet)
		if !isBullet {
			continue
		}

		if speaker, _, rustOnly := strings.Cut(suggestion, rustOnlyAdvice); rustOnly {
			suggestion = speaker + "."
		}

		advice = append(advice, strings.TrimSpace(suggestion))
	}

	return SyntaxError{Expression: expression, Problem: problem, Advice: advice}
}
