package shell

import (
	"errors"
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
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

	// Line is the failing line.
	Line string
}

// Error implements error.
func (scriptError ScriptError) Error() string {
	return fmt.Sprintf("line %d: %s", scriptError.Number, scriptError.Line)
}

// closest returns the word of known that is nearest to word, or "" when
// none is within two edits.
func closest(word string, known []string) string {
	const maxDistance = 2

	best := ""
	bestDistance := maxDistance + 1

	for _, candidate := range known {
		distance := editDistance(strings.ToLower(word), strings.ToLower(candidate))
		if distance < bestDistance {
			best, bestDistance = candidate, distance
		}
	}

	return best
}

// editDistance returns the Levenshtein distance between two words.
func editDistance(left, right string) int {
	previous := make([]int, len(right)+1)
	for index := range previous {
		previous[index] = index
	}

	for row := 1; row <= len(left); row++ {
		current := make([]int, len(right)+1)
		current[0] = row

		for column := 1; column <= len(right); column++ {
			cost := 1
			if left[row-1] == right[column-1] {
				cost = 0
			}

			current[column] = min(previous[column]+1, current[column-1]+1, previous[column-1]+cost)
		}

		previous = current
	}

	return previous[len(right)]
}
