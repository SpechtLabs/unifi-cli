package filter

import (
	"fmt"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// fieldKind is what a sample record says a field holds.
type fieldKind int

// The kinds of field Check tells apart.
const (
	// fieldUnknown is a field the sample does not hold, or one that mixes
	// kinds.
	fieldUnknown fieldKind = iota

	// fieldText is a field of text; its values say themselves what they
	// measure.
	fieldText

	// fieldNumber is a field of plain numbers: counts, bytes, rates.
	fieldNumber

	// fieldDuration is a field of time.Duration values.
	fieldDuration

	// fieldOther is a switch, an object or anything else.
	fieldOther
)

// Check validates the values of a filter against a sample record, which
// tells the type of each field: pass the Record of a value of the filtered
// type, with every time.Duration field put in as a time.Duration, because
// the JSON form of a duration is a plain number. Validate checks the field
// names; Check catches the terms that name a real field but can never match
// what the user meant, and would otherwise silently filter the wrong rows:
//
//   - a bare empty value, as in `name=`. An empty value has to be asked for
//     on purpose, with quotes: `name=""`.
//   - an ordering comparison of a numeric field with something that is not a
//     number, a size, a rate or a duration, as in `signalDbm<loud`.
//   - a duration compared with a field of plain numbers, as in `rxBytes>2h`,
//     and a size, rate or percentage compared with a duration field, as in
//     `uptime>5MB`.
//   - an ordering comparison with the ambiguous `5m` (mega or minutes) on a
//     field the sample does not hold, so that nothing tells which is meant.
//
// On a field of numbers `5m` is read as mega and on a duration field as
// minutes; Match does the same. Other fields the sample does not hold, such
// as optional ones, are not checked. A failing term has a cause of
// ValueError.
func Check(filter Filter, sample map[string]any) humane.Error {
	for _, term := range filter.terms {
		if term.operator == opFreeText {
			continue
		}

		if checkErr := term.check(kindOfField(sample, term)); checkErr != nil {
			return checkErr
		}
	}

	return nil
}

// check validates one field term against the kind of its field.
func (term term) check(field fieldKind) humane.Error {
	if term.value == "" && !term.quoted {
		return valueError(term, "The value is missing.",
			fmt.Sprintf("Add a value after the operator, for example `%s%s%s`.", term.field, string(term.operator), exampleValue(term.operator)),
			fmt.Sprintf("To match an empty %s on purpose, quote it: `%s%s\"\"`.", term.field, term.field, string(term.operator)))
	}

	if !term.numeric {
		return term.checkWord(field)
	}

	if !term.ordering() && term.operator != opEqual && term.operator != opNotEqual {
		return nil
	}

	return term.checkUnit(field)
}

// checkWord rejects ordering a numeric field against a value that is not a
// number.
func (term term) checkWord(field fieldKind) humane.Error {
	if !term.ordering() || term.isAddress || (field != fieldNumber && field != fieldDuration) {
		return nil
	}

	return valueError(term, fmt.Sprintf("%q is a number, and %q is not.", term.field, term.value),
		fmt.Sprintf("Compare %s with a number, for example `%s%s10`; sizes (`10MB`), rates (`5Mbps`) and durations (`2h`, `7d`) work too.",
			term.field, term.field, string(term.operator)),
		fmt.Sprintf("To compare it as text instead, use `=`, `~` or `^=`, as in `%s~%s`.", term.field, term.value))
}

// checkUnit rejects a numeric value whose unit does not fit the field.
func (term term) checkUnit(field fieldKind) humane.Error {
	unit := term.quantity.kind

	switch {
	case unit == kindAmbiguous && field == fieldUnknown && term.ordering():
		return valueError(term, fmt.Sprintf("%q can mean mega or minutes, and nothing tells which %q holds.", term.value, term.field),
			unitSpellings)
	case unit == kindDuration && field == fieldNumber:
		return valueError(term, fmt.Sprintf("%q is a plain number, and %q is a duration.", term.field, term.value),
			fmt.Sprintf("Compare %s with a number, a size or a rate, for example `%s%s10`, `%s%s5MB` or `%s%s5Mbps`.",
				term.field, term.field, string(term.operator), term.field, string(term.operator), term.field, string(term.operator)),
			unitSpellings)
	case unit == kindScaled && field == fieldDuration:
		return valueError(term, fmt.Sprintf("%q is a duration, and %q is not.", term.field, term.value),
			fmt.Sprintf("Compare %s with a duration, for example `%s%s90s`, `%s%s5min`, `%s%s2h` or `%s%s7d`.",
				term.field, term.field, string(term.operator), term.field, string(term.operator),
				term.field, string(term.operator), term.field, string(term.operator)),
			unitSpellings)
	}

	return nil
}

// unitSpellings is the advice that lists the spellings no field can
// misread.
const unitSpellings = "Spell the unit out: `5MB` for megabytes, `5Mbps` for megabits per second, `5M` for five million and `5min` for five minutes."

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

// kindOfField tells what the sample holds at the term's path. Lists on the
// way are searched element by element; values of different kinds make the
// field unknown.
func kindOfField(sample map[string]any, term term) fieldKind {
	kind, found := fieldUnknown, false

	visitLeaves(sample, term, 0, func(leaf any) {
		leafKind := kindOfLeaf(leaf)

		switch {
		case !found:
			kind, found = leafKind, true
		case kind != leafKind:
			kind = fieldUnknown
		}
	})

	return kind
}

// kindOfLeaf tells what one value of a sample is.
func kindOfLeaf(leaf any) fieldKind {
	switch leaf.(type) {
	case string:
		return fieldText
	case time.Duration:
		return fieldDuration
	}

	if _, numeric := quantityOf(leaf); numeric {
		return fieldNumber
	}

	return fieldOther
}

// visitLeaves calls visit for every value at the term's path, from a depth
// on.
func visitLeaves(value any, term term, depth int, visit func(leaf any)) {
	if list, isList := value.([]any); isList {
		for _, element := range list {
			visitLeaves(element, term, depth, visit)
		}

		return
	}

	if depth == len(term.path) {
		visit(value)

		return
	}

	object, isObject := value.(map[string]any)
	if !isObject {
		return
	}

	if next, exists := child(object, term.written[depth], term.path[depth]); exists {
		visitLeaves(next, term, depth+1, visit)
	}
}

// valueError builds the error for a term whose value does not fit.
func valueError(term term, reason string, advice ...string) humane.Error {
	return humane.Wrap(
		ValueError{Field: term.field, Operator: string(term.operator), Value: term.value, Reason: reason},
		fmt.Sprintf("The filter term `%s%s%s` cannot be applied.", term.field, string(term.operator), term.value),
		advice...,
	)
}
