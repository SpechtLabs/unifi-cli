package filter

import (
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	filtrs "github.com/spechtlabs/filtrs-go"
)

// Filter is a parsed filter expression. The zero value matches every record.
type Filter struct {
	// expression is the expression as the user typed it.
	expression string

	// parsed is the compiled filt-rs filter, nil for the empty expression.
	parsed *filtrs.Filter
}

// Parse parses a filter expression. An empty or blank expression yields the
// zero Filter, which matches every record without starting the filt-rs
// runtime; the first non-empty expression of a process compiles it.
//
// A malformed expression fails with a cause of SyntaxError that carries
// filt-rs's own description of the problem.
func Parse(expression string) (Filter, humane.Error) {
	if strings.TrimSpace(expression) == "" {
		return Filter{}, nil
	}

	parsed, parseErr := filtrs.Parse(expression, filtrs.WithFunctions(functions()...))
	if parseErr != nil {
		return Filter{}, syntaxError(expression, parseErr)
	}

	return Filter{expression: expression, parsed: parsed}, nil
}

// Match reports whether the record satisfies the filter. Field names are
// looked up the way Validate checks them: ignoring case, "-" and "_", with
// dotted paths into nested objects and through lists.
func (filter Filter) Match(record map[string]any) (bool, humane.Error) {
	if filter.parsed == nil {
		return true, nil
	}

	matched, matchErr := filter.parsed.Matches(target(record))
	if matchErr != nil {
		return false, humane.Wrap(matchErr,
			"The filter could not be evaluated against a record.",
			"Simplify the filter to find the part that fails, and run the command with `--output json` to see the record's fields.",
			"Report this at https://github.com/spechtlabs/unifi-cli/issues if it persists.")
	}

	return matched, nil
}

// Fields returns the field names the filter refers to, as the user typed
// them, sorted and without duplicates.
func (filter Filter) Fields() []string {
	if filter.parsed == nil {
		return nil
	}

	return filter.parsed.Properties()
}

// Empty reports whether the filter has no expression and so matches every
// record.
func (filter Filter) Empty() bool {
	return filter.parsed == nil
}

// String returns the expression the filter was parsed from.
func (filter Filter) String() string {
	return filter.expression
}
