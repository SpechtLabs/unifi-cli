package filter

import (
	"net/netip"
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

	// written holds the segments of field as the user typed them; a record
	// key spelled the same way is found without comparing every key.
	written []string

	// quantity is value as a number with its unit when numeric is true.
	quantity quantity

	// numeric reports whether value is a number, a size, a rate or a
	// duration.
	numeric bool

	// address is value as an IP address when isAddress is true.
	address netip.Addr

	// isAddress reports whether value is an IP address, which ordering
	// operators compare numerically.
	isAddress bool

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

// FreeText reports whether the filter has a free-text term, which matches
// against every text field of a record. Callers that can choose between a
// summary and the full record need the full one for such a filter.
func (filter Filter) FreeText() bool {
	return slices.ContainsFunc(filter.terms, func(term term) bool { return term.operator == opFreeText })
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

	// The negated operators match when no value satisfies their positive
	// counterpart.
	positive, negated := term.operator, false

	switch term.operator {
	case opNotEqual:
		positive, negated = opEqual, true
	case opNotContains:
		positive, negated = opContains, true
	case opFreeText, opEqual, opContains, opHasPrefix, opLess, opLessOrEqual, opGreater, opGreaterOrEqual:
	}

	matched, found := term.matchAt(record, 0, positive)
	if !found {
		// A field the record does not have behaves like an empty text.
		matched = term.matchLeaf(nil, positive)
	}

	return matched != negated
}

// matchAt walks the record along the term's path from a depth on and
// reports whether at least one value at its end satisfies the operator, and
// whether there was any value at all. Lists on the way are searched element
// by element. It visits the values in place instead of collecting them, so
// matching allocates nothing.
func (term term) matchAt(value any, depth int, operator operator) (matched bool, found bool) {
	if list, isList := value.([]any); isList {
		for _, element := range list {
			elementMatched, elementFound := term.matchAt(element, depth, operator)
			if elementMatched {
				return true, true
			}

			found = found || elementFound
		}

		return false, found
	}

	if depth == len(term.path) {
		return term.matchLeaf(value, operator), true
	}

	object, isObject := value.(map[string]any)
	if !isObject {
		return false, false
	}

	next, exists := child(object, term.written[depth], term.path[depth])
	if !exists {
		return false, false
	}

	return term.matchAt(next, depth+1, operator)
}

// matchLeaf applies a positive operator to one value of the record.
func (term term) matchLeaf(leaf any, operator operator) bool {
	switch operator {
	case opEqual:
		return term.equals(leaf)
	case opContains:
		return containsFold(textOf(leaf), term.lowered)
	case opHasPrefix:
		return hasPrefixFold(textOf(leaf), term.lowered)
	case opFreeText, opNotEqual, opNotContains, opLess, opLessOrEqual, opGreater, opGreaterOrEqual:
	}

	return term.compares(leaf, operator)
}

// equals reports whether the value equals the term's value: numerically when
// both are numbers whose units measure the same thing, else as
// case-insensitive text.
func (term term) equals(leaf any) bool {
	if term.numeric {
		if number, numeric := quantityOf(leaf); numeric {
			if left, right, compatible := comparable(number, term.quantity); compatible {
				return left == right
			}
		}
	}

	return strings.EqualFold(textOf(leaf), term.value)
}

// compares applies an ordering operator to one value of the record: IP
// addresses in address order, numbers numerically, everything else as
// case-insensitive text. A number never orders against text, and a size
// never against a duration.
func (term term) compares(leaf any, operator operator) bool {
	if leaf == nil {
		return false
	}

	if address, isAddress := term.addressOf(leaf); isAddress {
		return ordered(address.Compare(term.address), operator)
	}

	number, numeric := quantityOf(leaf)
	if numeric != term.numeric {
		return false
	}

	if !numeric {
		return ordered(compareFold(textOf(leaf), term.lowered), operator)
	}

	left, right, compatible := comparable(number, term.quantity)

	return compatible && ordered(compareNumbers(left, right), operator)
}

// addressOf returns a record value as an IP address when the term's value
// is one too.
func (term term) addressOf(leaf any) (netip.Addr, bool) {
	text, isText := leaf.(string)
	if !term.isAddress || !isText {
		return netip.Addr{}, false
	}

	return parseAddress(text)
}

// parseAddress reads an IPv4 or IPv6 address. IPv4-mapped IPv6 addresses
// are unmapped so that both spellings of an address compare equal.
func parseAddress(text string) (netip.Addr, bool) {
	// Rule out what cannot be an address before the parser allocates an
	// error for it.
	if text == "" || (text[0] != ':' && !isHexDigit(text[0])) {
		return netip.Addr{}, false
	}

	address, parseErr := netip.ParseAddr(text)
	if parseErr != nil {
		return netip.Addr{}, false
	}

	return address.Unmap(), true
}

// isHexDigit reports whether a byte is a hexadecimal digit.
func isHexDigit(character byte) bool {
	return isDigit(character) || (lowerByte(character) >= 'a' && lowerByte(character) <= 'f')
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
