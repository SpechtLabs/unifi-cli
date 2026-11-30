package manifest

import (
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"sort"
)

// Change is one field that differs between the desired and the actual
// configuration of an object.
type Change struct {
	// Path is the dotted path of the field inside the spec.
	Path string `json:"path" yaml:"path"`

	// Old is the actual value; nil when the field is not set.
	Old any `json:"old" yaml:"old"`

	// New is the desired value.
	New any `json:"new" yaml:"new"`

	// Secret marks a changed secret, whose old and new values are both
	// shown redacted.
	Secret bool `json:"secret,omitempty" yaml:"secret,omitempty"`
}

// normalize converts a decoded tree into canonical form so that values from
// YAML files and from the controller's JSON compare equal: every integer
// type and every integral float becomes int64, and map[any]any becomes
// map[string]any.
func normalize(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return normalizeMap(typed)
	case map[any]any:
		converted := make(map[string]any, len(typed))
		for key, item := range typed {
			converted[fmt.Sprint(key)] = normalize(item)
		}

		return converted
	case []any:
		converted := make([]any, 0, len(typed))
		for _, item := range typed {
			converted = append(converted, normalize(item))
		}

		return converted
	case int:
		return int64(typed)
	case int32:
		return int64(typed)
	case uint64:
		if typed <= math.MaxInt64 {
			return int64(typed)
		}

		return typed
	case float64:
		if typed == math.Trunc(typed) && math.Abs(typed) < 1<<53 {
			return int64(typed)
		}

		return typed
	}

	return value
}

// normalizeMap normalizes every value of a map; a nil map stays nil.
func normalizeMap(tree map[string]any) map[string]any {
	if tree == nil {
		return nil
	}

	converted := make(map[string]any, len(tree))
	for key, item := range tree {
		converted[key] = normalize(item)
	}

	return converted
}

// diff lists the fields of desired that actual does not already satisfy.
// Fields that only actual has are not differences: a manifest states what it
// cares about and leaves the rest to the controller's defaults.
func diff(prefix string, desired, actual map[string]any) []Change {
	changes := []Change{}

	for _, key := range sortedKeys(desired) {
		path := key
		if prefix != "" {
			path = prefix + "." + key
		}

		want := desired[key]
		have, present := actual[key]

		wantMap, wantIsMap := want.(map[string]any)
		haveMap, haveIsMap := have.(map[string]any)

		switch {
		case wantIsMap && haveIsMap:
			changes = append(changes, diff(path, wantMap, haveMap)...)
		case !present && isEmpty(want):
			// An explicitly empty desired value matches an absent one.
		case !reflect.DeepEqual(want, have):
			changes = append(changes, Change{Path: path, Old: have, New: want})
		}
	}

	return changes
}

// merge returns actual overlaid with desired: maps merge recursively, every
// other value of desired replaces the actual one.
func merge(actual, desired map[string]any) map[string]any {
	merged := make(map[string]any, len(actual)+len(desired))
	maps.Copy(merged, actual)

	for key, want := range desired {
		wantMap, wantIsMap := want.(map[string]any)
		haveMap, haveIsMap := merged[key].(map[string]any)

		if wantIsMap && haveIsMap {
			merged[key] = merge(haveMap, wantMap)
			continue
		}

		merged[key] = want
	}

	return merged
}

// isEmpty reports whether a value is nil, an empty string, map or list.
func isEmpty(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case string:
		return typed == ""
	case map[string]any:
		return len(typed) == 0
	case []any:
		return len(typed) == 0
	}

	return false
}

// sortedKeys returns a map's keys in sorted order.
func sortedKeys(tree map[string]any) []string {
	keys := make([]string, 0, len(tree))
	for key := range tree {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return slices.Clip(keys)
}

// Compare lists every field that differs between two versions of a spec,
// including fields that only before has (their New value is nil). Unlike the
// comparison planning uses, it treats after as the complete new state: it is
// what `set` and `edit` report after patching an object.
func Compare(before, after map[string]any) []Change {
	return compare("", normalizeMap(before), normalizeMap(after))
}

// compare is Compare on normalized trees. An object that exists on one side
// only is reported field by field, so that every change names a leaf.
func compare(prefix string, before, after map[string]any) []Change {
	changes := []Change{}

	for _, key := range unionKeys(before, after) {
		path := key
		if prefix != "" {
			path = prefix + "." + key
		}

		previous, next := before[key], after[key]

		previousMap, previousIsMap := previous.(map[string]any)
		nextMap, nextIsMap := next.(map[string]any)

		switch {
		case previousIsMap && nextIsMap,
			previousIsMap && next == nil && len(previousMap) > 0,
			nextIsMap && previous == nil && len(nextMap) > 0:
			changes = append(changes, compare(path, previousMap, nextMap)...)
		case !reflect.DeepEqual(previous, next):
			changes = append(changes, Change{Path: path, Old: previous, New: next})
		}
	}

	return changes
}

// unionKeys returns the keys of both maps in sorted order.
func unionKeys(left, right map[string]any) []string {
	keys := sortedKeys(left)

	for _, key := range sortedKeys(right) {
		if _, present := left[key]; !present {
			keys = append(keys, key)
		}
	}

	sort.Strings(keys)

	return keys
}

// Normalize returns a spec in canonical form: integral numbers as int64 and
// every nested map keyed by string, so that specs read from YAML, from flags
// and from the controller compare equal.
func Normalize(spec map[string]any) map[string]any {
	return normalizeMap(spec)
}
