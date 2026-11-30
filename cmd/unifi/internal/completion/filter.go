package completion

import (
	"strings"

	"github.com/spf13/cobra"
)

// filterOperators are the comparisons of a filter term, with what they
// mean, in the order they are offered.
func filterOperators() [][2]string {
	return [][2]string{
		{"=", "equals"},
		{"!=", "does not equal"},
		{"~", "contains"},
		{"!~", "does not contain"},
		{"^=", "starts with"},
		{"<", "less than"},
		{"<=", "at most"},
		{">", "greater than"},
		{">=", "at least"},
	}
}

// Filter completes a --filter expression: the field names of the list
// while a field is being typed, then, once a field is complete, the
// comparison operators. Values are not completed. Terms are separated by
// commas, and every candidate carries the terms typed before it, because a
// shell replaces the whole word.
func Filter(fields []string) Func {
	return func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		const directive = cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace

		before, term := "", toComplete
		if cut := strings.LastIndex(toComplete, ","); cut >= 0 {
			before, term = toComplete[:cut+1], toComplete[cut+1:]
		}

		// A term that holds an operator already is at its value.
		if strings.ContainsAny(term, "=~<>!^") || strings.ContainsAny(term, `"'`) {
			return nil, directive
		}

		return filterCandidates(fields, before, term), directive
	}
}

// filterCandidates completes one term of a filter: the fields that begin
// with it, or the operators once it is a whole field that begins no longer
// one. before holds the terms typed earlier.
func filterCandidates(fields []string, before, term string) []string {
	candidates := []string{}
	exact := false

	for _, field := range fields {
		exact = exact || field == term

		if strings.HasPrefix(strings.ToLower(field), strings.ToLower(term)) {
			candidates = append(candidates, before+field)
		}
	}

	if !exact || len(candidates) != 1 {
		return candidates
	}

	candidates = candidates[:0]

	for _, operator := range filterOperators() {
		candidates = append(candidates, describe(before+term+operator[0], operator[1]))
	}

	return candidates
}
