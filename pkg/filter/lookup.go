package filter

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

// target exposes a record to filt-rs: each property a filter names is
// looked up as a dotted path of the record.
type target map[string]any

// Get returns the value at a dotted path of the record, in a form filt-rs
// understands. A path that crosses a list yields the tuple of the values
// found below its elements, so `"IoT" in networks.name` works. A missing
// field, and an object, which the language has no type for, are null.
func (record target) Get(key string) any {
	leaves, listed := descend(map[string]any(record), strings.Split(key, pathSeparator), normalizePath(key))
	if listed {
		return leaves
	}

	if len(leaves) == 0 {
		return nil
	}

	return leaves[0]
}

// descend walks a value along a path and returns the values at its end,
// and whether a list was crossed on the way.
func descend(value any, written []string, path []string) (leaves []any, listed bool) {
	if list, isList := value.([]any); isList {
		leaves = []any{}

		for _, element := range list {
			found, _ := descend(element, written, path)
			leaves = append(leaves, found...)
		}

		return leaves, true
	}

	if len(path) == 0 {
		return []any{valueOf(value)}, false
	}

	object, isObject := value.(map[string]any)
	if !isObject {
		return nil, false
	}

	next, exists := child(object, written[0], path[0])
	if !exists {
		return nil, false
	}

	return descend(next, written[1:], path[1:])
}

// rfc3339Length is the length of the shortest RFC 3339 timestamp,
// "2006-01-02T15:04:05Z".
const rfc3339Length = 20

// valueOf converts a record value into a value of the filter language.
// Text that is an RFC 3339 timestamp becomes a datetime, because a record
// holds times as the text JSON gives them, and `connectedAt > ago(1h)`
// needs a datetime to compare with.
func valueOf(value any) any {
	switch typed := value.(type) {
	case string:
		if len(typed) >= rfc3339Length && typed[4] == '-' && typed[10] == 'T' {
			if moment, parseErr := time.Parse(time.RFC3339Nano, typed); parseErr == nil {
				return moment
			}
		}

		return typed
	case json.Number:
		number, parseErr := typed.Float64()
		if parseErr != nil {
			return typed.String()
		}

		return number
	case nil, bool, float64, float32, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, time.Time, time.Duration:
		return typed
	}

	// Objects, and anything else the language has no type for, are null.
	return nil
}

// pathSeparator separates the segments of a dotted field path.
const pathSeparator = "."

// normalizeKey makes field names comparable: lowercase, without "-" and "_".
func normalizeKey(key string) string {
	normalized := strings.Builder{}
	normalized.Grow(len(key))

	for _, character := range strings.ToLower(key) {
		if character != '-' && character != '_' {
			normalized.WriteRune(character)
		}
	}

	return normalized.String()
}

// normalizePath splits a dotted field name into normalized segments.
func normalizePath(field string) []string {
	segments := strings.Split(field, pathSeparator)
	for index, segment := range segments {
		segments[index] = normalizeKey(segment)
	}

	return segments
}

// sameKey reports whether a record key normalizes to an already normalized
// segment, without building the normalized key.
func sameKey(key string, segment string) bool {
	position := 0

	for index := 0; index < len(key); index++ {
		character := key[index]

		switch {
		case character == '-' || character == '_':
			continue
		case character >= utf8.RuneSelf:
			// Rare: fall back to the allocating comparison for keys that
			// are not ASCII.
			return normalizeKey(key) == segment
		case character >= 'A' && character <= 'Z':
			character += 'a' - 'A'
		}

		if position >= len(segment) || segment[position] != character {
			return false
		}

		position++
	}

	return position == len(segment)
}

// child finds the entry of an object for a path segment: the key spelled
// exactly as the filter spells it when there is one, else the key that
// normalizes to the segment. When several keys normalize to it, the one
// that sorts first wins, so the result does not depend on map order.
func child(object map[string]any, written string, segment string) (any, bool) {
	if value, exact := object[written]; exact {
		return value, true
	}

	best := ""
	found := false

	for key := range object {
		if (!found || key < best) && sameKey(key, segment) {
			best, found = key, true
		}
	}

	if !found {
		return nil, false
	}

	return object[best], true
}
