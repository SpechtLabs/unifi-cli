package manifest

import (
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// IsSystem reports whether the controller defines an object itself and does
// not let it be changed: the official API marks such objects with
// metadata.configurable false, the internal API with attr_no_edit.
func IsSystem(document api.Manifest) bool {
	if metadata, isObject := document.Status["metadata"].(map[string]any); isObject {
		if configurable, isFlag := metadata["configurable"].(bool); isFlag && !configurable {
			return true
		}
	}

	locked, _ := document.Status["attr_no_edit"].(bool)

	return locked
}

// IsUndeletable reports whether the controller needs an object to exist: the
// default network of a site, and what the internal API marks with
// attr_no_delete. Such objects can be changed but never deleted.
func IsUndeletable(document api.Manifest) bool {
	if isDefault, _ := document.Spec["default"].(bool); isDefault {
		return true
	}

	locked, _ := document.Status["attr_no_delete"].(bool)

	return locked
}

// KeyValues returns the values of a kind's key fields in an object's spec,
// as text; a field the spec does not have yields "".
func KeyValues(descriptor resource.Descriptor, spec map[string]any) []string {
	values := make([]string, 0, len(descriptor.KeyFields))

	for _, path := range descriptor.KeyFields {
		value, present := lookup(spec, path)
		if !present || value == nil {
			values = append(values, "")
			continue
		}

		values = append(values, fmt.Sprint(normalize(value)))
	}

	return values
}

// Identity returns what identifies an object within its kind and site: its
// name and the values of the kind's key fields. Two objects with the same
// identity can only be told apart by their IDs.
func Identity(descriptor resource.Descriptor, document api.Manifest) string {
	parts := append([]string{strings.ToLower(strings.TrimSpace(document.Metadata.Name))}, KeyValues(descriptor, document.Spec)...)

	return strings.Join(parts, "\x1f")
}

// Ambiguous returns, for each object, whether another object of the list
// shares its identity.
func Ambiguous(descriptor resource.Descriptor, documents []api.Manifest) []bool {
	counts := map[string]int{}
	for _, document := range documents {
		counts[Identity(descriptor, document)]++
	}

	ambiguous := make([]bool, 0, len(documents))
	for _, document := range documents {
		ambiguous = append(ambiguous, counts[Identity(descriptor, document)] > 1)
	}

	return ambiguous
}

// Candidates returns the indexes of the existing objects a manifest can
// mean. A manifest that carries the ID of an existing object means exactly
// that one. Otherwise it means the objects with its name whose key fields
// equal the ones the manifest states; key fields it leaves out match any
// value.
func Candidates(descriptor resource.Descriptor, wanted api.Manifest, existing []api.Manifest) []int {
	if wanted.Metadata.ID != "" {
		byID := slices.IndexFunc(existing, func(candidate api.Manifest) bool { return candidate.Metadata.ID == wanted.Metadata.ID })
		if byID >= 0 {
			return []int{byID}
		}
	}

	wantedKeys := KeyValues(descriptor, wanted.Spec)
	indexes := []int{}

	for index, candidate := range existing {
		if !sameName(candidate.Metadata.Name, wanted.Metadata.Name) {
			continue
		}

		if keysMatch(wantedKeys, KeyValues(descriptor, candidate.Spec)) {
			indexes = append(indexes, index)
		}
	}

	return indexes
}

// keysMatch reports whether every key value the manifest states equals the
// candidate's.
func keysMatch(wanted, candidate []string) bool {
	for index, value := range wanted {
		if value != "" && value != candidate[index] {
			return false
		}
	}

	return true
}

// Describe names an object unmistakably, for lists of candidates: its name,
// its key fields and its ID.
func Describe(descriptor resource.Descriptor, document api.Manifest) string {
	details := []string{}

	for index, value := range KeyValues(descriptor, document.Spec) {
		if value != "" {
			details = append(details, descriptor.KeyFields[index]+"="+value)
		}
	}

	details = append(details, "id="+document.Metadata.ID)

	return fmt.Sprintf("%q (%s)", document.Metadata.Name, strings.Join(details, ", "))
}

// ambiguousError explains a manifest that several existing objects match.
func ambiguousError(descriptor resource.Descriptor, wanted api.Manifest, existing []api.Manifest, indexes []int) humane.Error {
	advice := make([]string, 0, len(indexes)+2)
	for _, index := range indexes {
		advice = append(advice, "Candidate: "+Describe(descriptor, existing[index])+".")
	}

	advice = append(advice,
		"Set metadata.id in the manifest to the ID of the object you mean.",
		"Export with `unifi export --keep-ids` to get manifests that carry their IDs.")

	return humane.New(
		fmt.Sprintf("The manifest of the %s %q matches %d objects on the controller.", descriptor.Singular, wanted.Metadata.Name, len(indexes)),
		advice...)
}

// lookup returns the value at a dotted path of a spec.
func lookup(spec map[string]any, path string) (any, bool) {
	var current any = spec

	for segment := range strings.SplitSeq(path, ".") {
		object, isObject := current.(map[string]any)
		if !isObject {
			return nil, false
		}

		value, present := object[segment]
		if !present {
			return nil, false
		}

		current = value
	}

	return current, true
}
