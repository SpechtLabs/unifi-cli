package filter

import "fmt"

// SyntaxError reports a filter expression that Parse could not understand.
type SyntaxError struct {
	// Expression is the whole expression as the user typed it.
	Expression string

	// Term is the term of the expression that is malformed.
	Term string

	// Reason says what is wrong with the term, as a full sentence.
	Reason string
}

// Error implements error.
func (syntaxError SyntaxError) Error() string {
	return fmt.Sprintf("Invalid filter term %q: %s", syntaxError.Term, syntaxError.Reason)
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

// ValueError reports a filter term whose value cannot be compared with the
// field it names.
type ValueError struct {
	// Field is the field as the user typed it.
	Field string

	// Operator is the comparison as the user typed it.
	Operator string

	// Value is the value as the user typed it, without quotes.
	Value string

	// Reason says what is wrong with the value, as a full sentence.
	Reason string
}

// Error implements error.
func (valueError ValueError) Error() string {
	return fmt.Sprintf("Invalid filter term %q: %s", valueError.Field+valueError.Operator+valueError.Value, valueError.Reason)
}
