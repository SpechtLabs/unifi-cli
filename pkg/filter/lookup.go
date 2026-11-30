package filter

import (
	"maps"
	"slices"
	"strings"
)

// pathSeparator separates the segments of a dotted field path.
const pathSeparator = "."

// normalizeKey makes field names comparable: lowercase, without "-" and "_".
func normalizeKey(key string) string {
	return strings.NewReplacer("-", "", "_", "").Replace(strings.ToLower(key))
}

// normalizePath splits a dotted field name into normalized segments.
func normalizePath(field string) []string {
	segments := strings.Split(field, pathSeparator)
	for index, segment := range segments {
		segments[index] = normalizeKey(segment)
	}

	return segments
}

// lookup returns the scalar values found at a path of a record. Lists on the
// way are searched element by element, so a path can yield several values;
// a missing field yields none.
func lookup(value any, path []string) []any {
	if list, isList := value.([]any); isList {
		return lookupEach(list, path)
	}

	if len(path) == 0 {
		return []any{value}
	}

	object, isObject := value.(map[string]any)
	if !isObject {
		return nil
	}

	next, found := child(object, path[0])
	if !found {
		return nil
	}

	return lookup(next, path[1:])
}

// lookupEach collects the values found at a path in every element of a list.
func lookupEach(list []any, path []string) []any {
	leaves := make([]any, 0, len(list))
	for _, element := range list {
		leaves = append(leaves, lookup(element, path)...)
	}

	return leaves
}

// child finds the entry of an object whose normalized key equals the
// segment. Keys are visited in sorted order so the result is deterministic
// when two keys normalize to the same name.
func child(object map[string]any, segment string) (any, bool) {
	for _, key := range slices.Sorted(maps.Keys(object)) {
		if normalizeKey(key) == segment {
			return object[key], true
		}
	}

	return nil, false
}

// containsText reports whether any text inside the value, at any depth,
// contains the lowercase needle.
func containsText(value any, needle string) bool {
	switch typed := value.(type) {
	case string:
		return strings.Contains(strings.ToLower(typed), needle)
	case map[string]any:
		for _, element := range typed {
			if containsText(element, needle) {
				return true
			}
		}
	case []any:
		for _, element := range typed {
			if containsText(element, needle) {
				return true
			}
		}
	}

	return false
}
