package manifest

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// FieldCheck is the outcome of comparing the fields of a spec with the
// fields its kind is known to have.
type FieldCheck struct {
	// Unknown lists the top-level fields no object of the kind has.
	Unknown []string

	// Nested lists the dotted paths of unknown fields inside known
	// objects. They are worth a warning, not a refusal: nested objects
	// vary more than a kind's top level does.
	Nested []string

	// Suggestions maps an unknown top-level field to the known field that
	// is closest to it, when one is close.
	Suggestions map[string]string
}

// KnownFields returns the fields a kind is known to have: the union of the
// leaf and object paths of its existing objects, the fields its descriptor
// names (name, key fields, columns, declared fields), and extra, which a
// caller adds from what it knows itself, such as typed flags. Without
// existing objects there is nothing to learn from, and the result is nil:
// the first object of a kind cannot be checked.
func KnownFields(descriptor resource.Descriptor, existing []api.Manifest, extra []string) map[string]bool {
	if len(existing) == 0 {
		return nil
	}

	known := map[string]bool{}

	for _, object := range existing {
		addPaths(known, "", object.Spec)
	}

	declared := slices.Concat(descriptor.KeyFields, descriptor.Fields, descriptor.ReadOnlyFields, extra, []string{descriptor.NameField, descriptor.IDField})
	for _, column := range descriptor.Columns {
		declared = append(declared, column.Path, column.Join)
		declared = append(declared, column.Alternates...)
	}

	for field := range descriptor.Filter {
		declared = append(declared, field)
	}

	for _, path := range declared {
		addPrefixes(known, path)
	}

	return known
}

// addPaths records every path of a tree: objects and leaves alike.
func addPaths(known map[string]bool, prefix string, tree map[string]any) {
	for key, value := range tree {
		path := key
		if prefix != "" {
			path = prefix + "." + key
		}

		known[path] = true

		if object, isObject := value.(map[string]any); isObject {
			addPaths(known, path, object)
		}
	}
}

// addPrefixes records a dotted path and every prefix of it.
func addPrefixes(known map[string]bool, path string) {
	for index, char := range path {
		if char == '.' {
			known[path[:index]] = true
		}
	}

	if path != "" {
		known[path] = true
	}
}

// CheckFields compares the fields of a spec with the known ones. Fields
// that look like secrets are never reported: many controllers accept them
// without ever showing them. A nil known set checks nothing.
func CheckFields(spec map[string]any, known map[string]bool) FieldCheck {
	check := FieldCheck{Suggestions: map[string]string{}}
	if known == nil {
		return check
	}

	for _, key := range sortedKeys(spec) {
		if IsSecretKey(key, "") {
			continue
		}

		if !known[key] {
			check.Unknown = append(check.Unknown, key)

			if closest := closestField(key, known); closest != "" {
				check.Suggestions[key] = closest
			}

			continue
		}

		if object, isObject := spec[key].(map[string]any); isObject {
			check.Nested = appendUnknownNested(check.Nested, key, object, known)
		}
	}

	return check
}

// appendUnknownNested collects the unknown paths below a known object. An
// object that no existing object gives any field holds free-form data, such
// as a map keyed by identifiers, and is left alone.
func appendUnknownNested(unknown []string, prefix string, object map[string]any, known map[string]bool) []string {
	if !hasKnownChild(known, prefix) {
		return unknown
	}

	for _, key := range sortedKeys(object) {
		path := prefix + "." + key

		switch child, isObject := object[key].(map[string]any); {
		case IsSecretKey(key, prefix):
		case !known[path]:
			unknown = append(unknown, path)
		case isObject:
			unknown = appendUnknownNested(unknown, path, child, known)
		}
	}

	return unknown
}

// hasKnownChild reports whether any known path lies below prefix.
func hasKnownChild(known map[string]bool, prefix string) bool {
	for path := range known {
		if strings.HasPrefix(path, prefix+".") {
			return true
		}
	}

	return false
}

// Error returns the refusal for unknown top-level fields, or nil when there
// are none. label names the object; forceFlag is how the caller's user can
// insist.
func (check FieldCheck) Error(label, forceFlag string) humane.Error {
	if len(check.Unknown) == 0 {
		return nil
	}

	advice := make([]string, 0, len(check.Unknown)+2)

	for _, field := range check.Unknown {
		if closest, suggested := check.Suggestions[field]; suggested {
			advice = append(advice, fmt.Sprintf("Did you mean %q instead of %q?", closest, field))
		}
	}

	advice = append(advice,
		"Compare the field names with an existing object: `get <name> --output yaml` shows them as the controller spells them.",
		fmt.Sprintf("Pass `%s` to send the field anyway; the controller may know fields that no object on this site uses yet.", forceFlag))

	problem := fmt.Sprintf("The %s has the field %s, which no object of its kind on this site has.", label, quotedList(check.Unknown))
	if len(check.Unknown) > 1 {
		problem = fmt.Sprintf("The %s has the fields %s, which no object of its kind on this site has.", label, quotedList(check.Unknown))
	}

	return humane.New(problem, advice...)
}

// Warnings words the unknown nested fields, one sentence per field.
func (check FieldCheck) Warnings(label string) []string {
	warnings := make([]string, 0, len(check.Nested))

	for _, path := range check.Nested {
		warnings = append(warnings, fmt.Sprintf("The %s sets %q, which no object of its kind on this site has; it is sent to the controller anyway.", label, path))
	}

	return warnings
}

// maxFieldDistance is how many edits apart two field names may be for one
// to be suggested for the other.
const maxFieldDistance = 3

// closestField returns the known top-level field closest to an unknown one,
// or "" when none is close. A known field that ends with the unknown one,
// as "static-route_distance" ends with "distance", is the best match.
func closestField(unknown string, known map[string]bool) string {
	best, bestDistance := "", maxFieldDistance+1
	lowered := strings.ToLower(unknown)

	for _, candidate := range slices.Sorted(mapKeys(known)) {
		if strings.Contains(candidate, ".") {
			continue
		}

		candidateLowered := strings.ToLower(candidate)
		if strings.HasSuffix(candidateLowered, "_"+lowered) || strings.HasSuffix(candidateLowered, "-"+lowered) {
			return candidate
		}

		if distance := editDistance(lowered, candidateLowered); distance < bestDistance {
			best, bestDistance = candidate, distance
		}
	}

	return best
}

// mapKeys iterates over the keys of a set.
func mapKeys(set map[string]bool) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for key := range set {
			if !yield(key) {
				return
			}
		}
	}
}

// editDistance returns the Levenshtein distance between two strings.
func editDistance(left, right string) int {
	previous := make([]int, len(right)+1)
	for index := range previous {
		previous[index] = index
	}

	for leftIndex := 1; leftIndex <= len(left); leftIndex++ {
		current := make([]int, len(right)+1)
		current[0] = leftIndex

		for rightIndex := 1; rightIndex <= len(right); rightIndex++ {
			cost := 1
			if left[leftIndex-1] == right[rightIndex-1] {
				cost = 0
			}

			current[rightIndex] = min(previous[rightIndex]+1, current[rightIndex-1]+1, previous[rightIndex-1]+cost)
		}

		previous = current
	}

	return previous[len(right)]
}

// CheckRequired refuses a spec that lacks what its kind requires of it: a
// WiFi network with a personal security mode and no passphrase, or one of
// the wrong length. It looks at the spec as it will be sent, with redacted
// values already replaced by what the controller has. label names the
// object in the error.
func CheckRequired(descriptor resource.Descriptor, spec map[string]any, label string) humane.Error {
	for _, requirement := range descriptor.Required {
		condition, _ := Lookup(spec, requirement.WhenPath)
		if !strings.HasSuffix(fmt.Sprint(condition), requirement.WhenSuffix) {
			continue
		}

		value, _ := Lookup(spec, requirement.Path)

		text, isText := value.(string)
		if !isText || text == "" {
			return humane.New(
				fmt.Sprintf("The %s uses %s but has no %s.", label, fmt.Sprint(condition), requirement.Label),
				fmt.Sprintf("Set %q in the manifest.", requirement.Path),
				fmt.Sprintf("For an object the controller already has, %q keeps its current value.", Redacted))
		}

		length := utf8.RuneCountInString(text)
		if (requirement.MinLength > 0 && length < requirement.MinLength) || (requirement.MaxLength > 0 && length > requirement.MaxLength) {
			return humane.New(
				fmt.Sprintf("The %s of the %s has %d characters; it needs %d to %d.", requirement.Label, label, length, requirement.MinLength, requirement.MaxLength),
				fmt.Sprintf("Correct %q in the manifest.", requirement.Path))
		}
	}

	return nil
}
