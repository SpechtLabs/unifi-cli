package filter

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// operatorCharacters are the characters an operator can start with.
const operatorCharacters = "=!~^<>"

// quoteCharacters are the characters that open and close a quoted value.
const quoteCharacters = `"'`

// operatorSpellings lists every way to write an operator, longest first so
// that "<=" is not read as "<".
var operatorSpellings = []struct {
	spelling string
	operator operator
}{
	{spelling: "==", operator: opEqual},
	{spelling: "!=", operator: opNotEqual},
	{spelling: "!~", operator: opNotContains},
	{spelling: "^=", operator: opHasPrefix},
	{spelling: "<=", operator: opLessOrEqual},
	{spelling: ">=", operator: opGreaterOrEqual},
	{spelling: "=", operator: opEqual},
	{spelling: "~", operator: opContains},
	{spelling: "<", operator: opLess},
	{spelling: ">", operator: opGreater},
}

// syntaxFault is a parse failure before it is turned into a humane error.
type syntaxFault struct {
	// term is the malformed term.
	term string

	// reason says what is wrong, as a full sentence.
	reason string

	// advice tells how to fix this particular fault.
	advice string
}

// Parse reads a filter expression. See the package documentation for the
// grammar. An empty expression yields a filter that matches every record. A
// malformed expression fails with a cause of SyntaxError.
func Parse(expression string) (Filter, humane.Error) {
	filter := Filter{expression: expression}
	if strings.TrimSpace(expression) == "" {
		return filter, nil
	}

	texts, fault := splitTerms(expression)
	if fault != nil {
		return Filter{}, syntaxError(expression, fault)
	}

	for _, text := range texts {
		parsed, termFault := parseTerm(text)
		if termFault != nil {
			return Filter{}, syntaxError(expression, termFault)
		}

		filter.terms = append(filter.terms, parsed)
	}

	return filter, nil
}

// syntaxError turns a fault into the error Parse returns.
func syntaxError(expression string, fault *syntaxFault) humane.Error {
	return humane.Wrap(
		SyntaxError{Expression: expression, Term: fault.term, Reason: fault.reason},
		fmt.Sprintf("The filter %q is not valid: %s", expression, fault.reason),
		fault.advice,
		"Write a filter as comma-separated terms of the form `field<op>value`, for example `--filter 'type=WIRELESS,name~phone,rxBytes>10MB'`.",
		"Use one of the operators =, !=, ~ (contains), !~, ^= (starts with), <, <=, > and >=, or a bare word to search all text fields.",
	)
}

// splitTerms cuts an expression at every "," and "&&" outside quotes.
func splitTerms(expression string) ([]string, *syntaxFault) {
	terms := []string{}
	start := 0
	quote := byte(0)

	for index := 0; index < len(expression); index++ {
		character := expression[index]

		switch {
		case quote != 0:
			if character == quote {
				quote = 0
			}
		case opensQuote(expression, index):
			quote = character
		case character == ',':
			terms = append(terms, expression[start:index])
			start = index + 1
		case strings.HasPrefix(expression[index:], "&&"):
			terms = append(terms, expression[start:index])
			start = index + 2
			index++
		}
	}

	if quote != 0 {
		return nil, unterminatedQuote(expression[start:], quote)
	}

	return trimTerms(append(terms, expression[start:]))
}

// opensQuote reports whether the character at index opens a quoted value. A
// quote character only does so at the start of a term or a value, so the
// apostrophe in `name~Cedi's` is ordinary text.
func opensQuote(text string, index int) bool {
	if strings.IndexByte(quoteCharacters, text[index]) < 0 {
		return false
	}

	before := strings.TrimSpace(text[:index])
	if before == "" {
		return true
	}

	return strings.IndexByte(operatorCharacters+",&", before[len(before)-1]) >= 0
}

// trimTerms removes surrounding space and rejects empty terms.
func trimTerms(terms []string) ([]string, *syntaxFault) {
	for index, text := range terms {
		terms[index] = strings.TrimSpace(text)
		if terms[index] != "" {
			continue
		}

		return nil, &syntaxFault{
			term:   "",
			reason: "It contains an empty term.",
			advice: "Remove the doubled, leading or trailing separator (`,` or `&&`).",
		}
	}

	return terms, nil
}

// unterminatedQuote describes a quote that is never closed.
func unterminatedQuote(text string, quote byte) *syntaxFault {
	return &syntaxFault{
		term:   strings.TrimSpace(text),
		reason: fmt.Sprintf("A value opened with %c is never closed.", quote),
		advice: fmt.Sprintf("Add the closing %c, and wrap the whole filter in the other kind of quote so the shell keeps it intact.", quote),
	}
}

// parseTerm reads one trimmed, non-empty term.
func parseTerm(text string) (term, *syntaxFault) {
	position := operatorPosition(text)
	if position < 0 {
		return parseFreeText(text)
	}

	spelling, matched := operatorAt(text[position:])
	if spelling == "" {
		return term{}, &syntaxFault{
			term:   text,
			reason: fmt.Sprintf("The operator starting with %q is incomplete.", text[position:position+1]),
			advice: "Use `!=` for not equal, `!~` for does not contain, or `^=` for starts with; quote the value if the character belongs to it.",
		}
	}

	field := strings.TrimSpace(text[:position])
	if fault := checkField(text, field); fault != nil {
		return term{}, fault
	}

	written := strings.TrimSpace(text[position+len(spelling):])

	value, fault := unquote(text, written)
	if fault != nil {
		return term{}, fault
	}

	parsed, fault := newTerm(text, field, matched, value)
	parsed.quoted = written != "" && strings.IndexByte(quoteCharacters, written[0]) >= 0

	return parsed, fault
}

// newTerm assembles a field term and checks that its value suits the
// operator.
func newTerm(text string, field string, operator operator, value string) (term, *syntaxFault) {
	number, numeric := parseQuantity(value)
	address, isAddress := parseAddress(value)

	if value == "" && operator != opEqual && operator != opNotEqual {
		return term{}, &syntaxFault{
			term:   text,
			reason: fmt.Sprintf("The operator %q needs a value.", string(operator)),
			advice: fmt.Sprintf("Add a value after the operator, for example `%s%s%s`.", field, string(operator), exampleValue(operator)),
		}
	}

	return term{
		field:     field,
		path:      normalizePath(field),
		written:   strings.Split(field, pathSeparator),
		operator:  operator,
		value:     value,
		lowered:   strings.ToLower(value),
		quantity:  number,
		numeric:   numeric,
		address:   address,
		isAddress: isAddress,
	}, nil
}

// exampleValue returns a value that fits the operator, for advice.
func exampleValue(operator operator) string {
	switch operator {
	case opContains, opNotContains, opHasPrefix:
		return "text"
	}

	return "10MB"
}

// parseFreeText reads a term without an operator.
func parseFreeText(text string) (term, *syntaxFault) {
	value, fault := unquote(text, text)
	if fault != nil {
		return term{}, fault
	}

	if strings.TrimSpace(value) == "" {
		return term{}, &syntaxFault{
			term:   text,
			reason: "The search text is empty.",
			advice: "Put the text to search for between the quotes, or remove the term.",
		}
	}

	return term{operator: opFreeText, value: value, lowered: strings.ToLower(value)}, nil
}

// operatorPosition returns the index of the first operator character outside
// quotes, or -1 when the term has none.
func operatorPosition(text string) int {
	quote := byte(0)

	for index := 0; index < len(text); index++ {
		character := text[index]

		switch {
		case quote != 0:
			if character == quote {
				quote = 0
			}
		case opensQuote(text, index):
			quote = character
		case strings.IndexByte(operatorCharacters, character) >= 0:
			return index
		}
	}

	return -1
}

// operatorAt returns the operator the text starts with and how it is
// spelled, or an empty spelling when the text starts with none.
func operatorAt(text string) (string, operator) {
	for _, candidate := range operatorSpellings {
		if strings.HasPrefix(text, candidate.spelling) {
			return candidate.spelling, candidate.operator
		}
	}

	return "", opFreeText
}

// checkField rejects a missing or malformed field name.
func checkField(text string, field string) *syntaxFault {
	if field == "" {
		return &syntaxFault{
			term:   text,
			reason: "There is no field name before the operator.",
			advice: "Name the field to compare, for example `name=value`; quote the term to search for text that contains an operator character.",
		}
	}

	for segment := range strings.SplitSeq(field, pathSeparator) {
		if segment == "" || strings.Trim(segment, fieldCharacters) != "" {
			return &syntaxFault{
				term:   text,
				reason: fmt.Sprintf("%q is not a valid field name.", field),
				advice: "Use a field name made of letters, digits, `_` and `-`, with `.` between the levels of a nested field, for example `uplink.deviceName`.",
			}
		}
	}

	return nil
}

// fieldCharacters are the characters a field name segment is made of.
const fieldCharacters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-"

// unquote removes the quotes around a quoted value and returns a bare value
// unchanged.
func unquote(text string, value string) (string, *syntaxFault) {
	if value == "" || strings.IndexByte(quoteCharacters, value[0]) < 0 {
		return value, nil
	}

	quote := value[0]

	closing := strings.IndexByte(value[1:], quote)
	if closing < 0 {
		return "", unterminatedQuote(text, quote)
	}

	if closing != len(value)-2 {
		return "", &syntaxFault{
			term:   text,
			reason: fmt.Sprintf("There is text after the closing %c.", quote),
			advice: "Put the whole value inside one pair of quotes, or separate the next term with `,`.",
		}
	}

	return value[1 : len(value)-1], nil
}
