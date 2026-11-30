package filter

import (
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// The limits on how different a field may be from its suggestion: at most a
// third of its length, but always at least minimumSuggestionDistance edits.
const (
	minimumSuggestionDistance = 2
	suggestionDistanceDivisor = 3
)

// Validate checks that every field a filter refers to is one of the known
// fields. Names are compared the way Match looks fields up: ignoring case,
// "-" and "_". A dotted path is also accepted when a known field is one of
// its parents, so knowing "uplink" permits "uplink.deviceName". Without any
// known fields there is nothing to check against and Validate succeeds.
//
// An unknown field fails with a cause of UnknownFieldError and, when a known
// field is close enough, a "did you mean" suggestion.
func Validate(filter Filter, knownFields []string) humane.Error {
	if len(knownFields) == 0 {
		return nil
	}

	for _, field := range filter.Fields() {
		if isKnown(field, knownFields) {
			continue
		}

		return unknownField(field, knownFields)
	}

	return nil
}

// isKnown reports whether the field, or one of its parents, is known.
func isKnown(field string, knownFields []string) bool {
	normalized := strings.Join(normalizePath(field), pathSeparator)

	for _, known := range knownFields {
		candidate := strings.Join(normalizePath(known), pathSeparator)
		if normalized == candidate || strings.HasPrefix(normalized, candidate+pathSeparator) {
			return true
		}
	}

	return false
}

// unknownField builds the error for a field that is not known.
func unknownField(field string, knownFields []string) humane.Error {
	sorted := slices.Sorted(slices.Values(knownFields))
	suggestion := suggest(field, sorted)

	advice := []string{}
	if suggestion != "" {
		advice = append(advice, fmt.Sprintf("Did you mean %q? Replace %q with it in the filter.", suggestion, field))
	}

	advice = append(advice,
		fmt.Sprintf("Filter on one of the available fields: %s.", strings.Join(sorted, ", ")),
		"Run the command with `--output json` to see the fields of each record.",
	)

	return humane.Wrap(
		UnknownFieldError{Field: field, Suggestion: suggestion, Known: sorted},
		fmt.Sprintf("The filter refers to the unknown field %q.", field),
		advice...,
	)
}

// suggest returns the known field closest to the unknown one, or nothing
// when none is close enough to be a plausible typo.
func suggest(field string, knownFields []string) string {
	normalized := normalizeKey(field)
	limit := max(minimumSuggestionDistance, len(normalized)/suggestionDistanceDivisor)

	best := ""
	bestDistance := limit + 1

	for _, known := range knownFields {
		distance := levenshtein(normalized, normalizeKey(known))
		if distance < bestDistance {
			best = known
			bestDistance = distance
		}
	}

	return best
}

// levenshtein returns the number of single-character edits that turn one
// text into the other.
func levenshtein(left string, right string) int {
	leftRunes := []rune(left)
	rightRunes := []rune(right)

	previous := make([]int, len(rightRunes)+1)
	for column := range previous {
		previous[column] = column
	}

	for row, leftRune := range leftRunes {
		current := make([]int, len(rightRunes)+1)
		current[0] = row + 1

		for column, rightRune := range rightRunes {
			cost := 1
			if leftRune == rightRune {
				cost = 0
			}

			current[column+1] = min(previous[column+1]+1, current[column]+1, previous[column]+cost)
		}

		previous = current
	}

	return previous[len(rightRunes)]
}
