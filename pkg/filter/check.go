package filter

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// Check validates the values of a filter against a sample record, which
// tells the type of each field: pass the Record of a zero value of the
// filtered type. Validate checks the field names; Check catches the terms
// that name a real field but can never match what the user meant, and would
// otherwise silently filter everything away:
//
//   - a bare empty value, as in `name=`. An empty value has to be asked for
//     on purpose, with quotes: `name=""`.
//   - an ordering comparison of a numeric field with something that is not a
//     number, a size, a rate or a duration, as in `signalDbm<loud`.
//
// Fields the sample does not hold, such as optional ones, are not checked.
// A failing term has a cause of ValueError.
func Check(filter Filter, sample map[string]any) humane.Error {
	for _, term := range filter.terms {
		if term.operator == opFreeText {
			continue
		}

		if term.value == "" && !term.quoted {
			return valueError(term, "The value is missing.",
				fmt.Sprintf("Add a value after the operator, for example `%s%s%s`.", term.field, string(term.operator), exampleValue(term.operator)),
				fmt.Sprintf("To match an empty %s on purpose, quote it: `%s%s\"\"`.", term.field, term.field, string(term.operator)))
		}

		if !term.ordering() || term.numeric || !numericField(sample, term.path) {
			continue
		}

		return valueError(term, fmt.Sprintf("%q is a number, and %q is not.", term.field, term.value),
			fmt.Sprintf("Compare %s with a number, for example `%s%s10`; sizes (`10MB`), rates (`5Mbps`) and durations (`2h`, `7d`) work too.",
				term.field, term.field, string(term.operator)),
			fmt.Sprintf("To compare it as text instead, use `=`, `~` or `^=`, as in `%s~%s`.", term.field, term.value))
	}

	return nil
}

// ordering reports whether the term compares by order.
func (term term) ordering() bool {
	switch term.operator {
	case opLess, opLessOrEqual, opGreater, opGreaterOrEqual:
		return true
	case opFreeText, opEqual, opNotEqual, opContains, opNotContains, opHasPrefix:
		return false
	}

	return false
}

// numericField reports whether the sample holds numbers, and nothing else,
// at the path.
func numericField(sample map[string]any, path []string) bool {
	leaves := lookup(sample, path)
	if len(leaves) == 0 {
		return false
	}

	for _, leaf := range leaves {
		if _, isText := leaf.(string); isText {
			return false
		}

		if _, numeric := numberOf(leaf); !numeric {
			return false
		}
	}

	return true
}

// valueError builds the error for a term whose value does not fit.
func valueError(term term, reason string, advice ...string) humane.Error {
	return humane.Wrap(
		ValueError{Field: term.field, Operator: string(term.operator), Value: term.value, Reason: reason},
		fmt.Sprintf("The filter term `%s%s%s` cannot be applied.", term.field, string(term.operator), term.value),
		advice...,
	)
}
