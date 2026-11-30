package completion

import (
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

// filterOperators are the comparisons of the filter language, with what
// they mean, in the order they are offered.
func filterOperators() [][2]string {
	return [][2]string{
		{"==", "equals"},
		{"!=", "does not equal"},
		{"contains", "contains"},
		{"startswith", "starts with"},
		{"endswith", "ends with"},
		{"like", "matches a pattern with * and ?"},
		{"in", "is one of a list"},
		{"<", "less than"},
		{"<=", "at most"},
		{">", "greater than"},
		{">=", "at least"},
	}
}

// filterConnectives join one condition of a filter to the next.
func filterConnectives() [][2]string {
	return [][2]string{
		{"&&", "and"},
		{"||", "or"},
	}
}

// Filter completes a --filter expression: the field names of the list
// while a field is being typed; once a field is complete, the comparison
// operators; and after a value, `&&` and `||`. Values are not completed.
// Every candidate carries the text typed before it, because a shell
// replaces the whole word.
func Filter(fields []string) Func {
	return func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		const directive = cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace

		// Inside a quoted value there is nothing to offer.
		if strings.Count(toComplete, `"`)%2 == 1 {
			return []string{}, directive
		}

		word := strings.TrimLeftFunc(toComplete[len(strings.TrimRightFunc(toComplete, isFieldRune)):], isDigitRune)
		before := toComplete[:len(toComplete)-len(word)]

		if word != "" && afterField(fields, before) {
			return operatorCandidates(before, word), directive
		}

		if word != "" {
			return fieldCandidates(fields, before, word), directive
		}

		return nextCandidates(fields, before), directive
	}
}

// fieldCandidates completes a field: the fields that begin with the word,
// or the operators once it is a whole field that begins no longer one.
func fieldCandidates(fields []string, before, word string) []string {
	candidates := []string{}
	exact := false

	for _, field := range fields {
		exact = exact || field == word

		if strings.HasPrefix(strings.ToLower(field), strings.ToLower(word)) {
			candidates = append(candidates, before+field)
		}
	}

	if !exact || len(candidates) != 1 {
		return candidates
	}

	return offer(before+word+" ", filterOperators())
}

// afterField reports whether the text before the word ends with a whole
// field and a space, so that the word is an operator being typed.
func afterField(fields []string, before string) bool {
	trimmed := strings.TrimRight(before, " ")
	if trimmed == before {
		return false
	}

	return slices.Contains(fields, trimmed[len(strings.TrimRightFunc(trimmed, isFieldRune)):])
}

// operatorCandidates completes an operator word, such as `cont`.
func operatorCandidates(before, word string) []string {
	matching := [][2]string{}

	for _, operator := range filterOperators() {
		if strings.HasPrefix(operator[0], strings.ToLower(word)) {
			matching = append(matching, operator)
		}
	}

	return offer(before, matching)
}

// nextCandidates completes after a space or a symbol: fields where a
// condition starts, operators after a field, and `&&` or `||` after a value.
func nextCandidates(fields []string, before string) []string {
	trimmed := strings.TrimRight(before, " ")
	if trimmed == "" || strings.HasSuffix(trimmed, "&&") || strings.HasSuffix(trimmed, "||") ||
		strings.HasSuffix(trimmed, "(") || strings.HasSuffix(trimmed, "!") {
		return fieldCandidates(fields, before, "")
	}

	// Only a finished word is followed by something new.
	if trimmed == before {
		return []string{}
	}

	last := trimmed[len(strings.TrimRightFunc(trimmed, isFieldRune)):]

	if slices.Contains(fields, last) {
		return offer(before, filterOperators())
	}

	if isOperator(trimmed) {
		return []string{}
	}

	return offer(before, filterConnectives())
}

// isOperator reports whether the text ends with a comparison, after which
// a value comes.
func isOperator(text string) bool {
	for _, operator := range filterOperators() {
		if !strings.HasSuffix(text, operator[0]) {
			continue
		}

		// A word operator must be a whole word: `contains`, not
		// `fieldcontains`.
		rest := strings.TrimSuffix(text, operator[0])
		if !isFieldRune([]rune(operator[0])[0]) || rest == "" || !isFieldRune(rune(rest[len(rest)-1])) {
			return true
		}
	}

	return false
}

// offer lists the words of a table, each with the text before it and a
// space after it, and described.
func offer(before string, words [][2]string) []string {
	candidates := make([]string, 0, len(words))
	for _, word := range words {
		candidates = append(candidates, describe(before+word[0]+" ", word[1]))
	}

	return candidates
}

// isFieldRune reports whether a character can be part of a field name.
func isFieldRune(character rune) bool {
	return character == '_' || character == '.' || character == '-' || isDigitRune(character) ||
		(character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z')
}

// isDigitRune reports whether a character is a decimal digit. A number is
// a value, never the start of a field.
func isDigitRune(character rune) bool {
	return character >= '0' && character <= '9'
}
