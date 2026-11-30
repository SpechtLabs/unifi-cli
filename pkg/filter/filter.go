package filter

import (
	"slices"
	"strings"
)

// operator is the comparison a term performs.
type operator string

// The operators of the filter language. opFreeText marks a term without an
// operator.
const (
	opFreeText       operator = ""
	opEqual          operator = "="
	opNotEqual       operator = "!="
	opContains       operator = "~"
	opNotContains    operator = "!~"
	opHasPrefix      operator = "^="
	opLess           operator = "<"
	opLessOrEqual    operator = "<="
	opGreater        operator = ">"
	opGreaterOrEqual operator = ">="
)

// term is one parsed condition of a filter.
type term struct {
	// field is the field name as the user typed it, empty for free text.
	field string

	// path is the normalized lookup path derived from field.
	path []string

	// operator is the comparison to perform.
	operator operator

	// value is the right-hand side with quotes removed.
	value string

	// lowered is value in lowercase, for case-insensitive matching.
	lowered string

	// number is value as a number when numeric is true.
	number float64

	// numeric reports whether value is a number, a size, a rate or a
	// duration.
	numeric bool

	// quoted reports whether the value was written in quotes, which is
	// how an empty value is asked for on purpose.
	quoted bool
}

// Filter is a parsed filter expression. The zero value matches every record.
type Filter struct {
	expression string
	terms      []term
}

// Match reports whether the record satisfies every term of the filter.
func (filter Filter) Match(record map[string]any) bool {
	for _, term := range filter.terms {
		if !term.match(record) {
			return false
		}
	}

	return true
}

// Fields returns the field names the filter refers to, as the user typed
// them, without duplicates and in order of first appearance. Free-text terms
// name no field.
func (filter Filter) Fields() []string {
	fields := []string{}

	for _, term := range filter.terms {
		if term.operator == opFreeText || slices.Contains(fields, term.field) {
			continue
		}

		fields = append(fields, term.field)
	}

	return fields
}

// Empty reports whether the filter has no terms and so matches every record.
func (filter Filter) Empty() bool {
	return len(filter.terms) == 0
}

// String returns the expression the filter was parsed from.
func (filter Filter) String() string {
	return filter.expression
}

// match reports whether the record satisfies the term.
func (term term) match(record map[string]any) bool {
	if term.operator == opFreeText {
		return containsText(record, term.lowered)
	}

	leaves := lookup(record, term.path)
	if len(leaves) == 0 {
		leaves = []any{nil}
	}

	switch term.operator {
	case opNotEqual:
		return !term.matchAny(leaves, opEqual)
	case opNotContains:
		return !term.matchAny(leaves, opContains)
	}

	return term.matchAny(leaves, term.operator)
}

// matchAny reports whether at least one of the values satisfies the
// operator.
func (term term) matchAny(leaves []any, operator operator) bool {
	for _, leaf := range leaves {
		if term.matchLeaf(leaf, operator) {
			return true
		}
	}

	return false
}

// matchLeaf applies a positive operator to one value of the record.
func (term term) matchLeaf(leaf any, operator operator) bool {
	switch operator {
	case opEqual:
		return term.equals(leaf)
	case opContains:
		return strings.Contains(strings.ToLower(textOf(leaf)), term.lowered)
	case opHasPrefix:
		return strings.HasPrefix(strings.ToLower(textOf(leaf)), term.lowered)
	}

	return term.compares(leaf, operator)
}

// equals reports whether the value equals the term's value: numerically when
// both are numbers, else as case-insensitive text.
func (term term) equals(leaf any) bool {
	if number, numeric := numberOf(leaf); numeric && term.numeric {
		return number == term.number
	}

	return strings.EqualFold(textOf(leaf), term.value)
}

// compares applies an ordering operator to one value of the record.
func (term term) compares(leaf any, operator operator) bool {
	if leaf == nil {
		return false
	}

	number, numeric := numberOf(leaf)
	if numeric != term.numeric {
		return false
	}

	order := strings.Compare(strings.ToLower(textOf(leaf)), term.lowered)
	if numeric {
		order = compareNumbers(number, term.number)
	}

	return ordered(order, operator)
}

// compareNumbers orders two numbers like strings.Compare orders text.
func compareNumbers(left float64, right float64) int {
	switch {
	case left < right:
		return -1
	case left > right:
		return 1
	}

	return 0
}

// ordered reports whether a comparison result satisfies an ordering
// operator.
func ordered(order int, operator operator) bool {
	switch operator {
	case opLess:
		return order < 0
	case opLessOrEqual:
		return order <= 0
	case opGreater:
		return order > 0
	case opGreaterOrEqual:
		return order >= 0
	}

	return false
}
