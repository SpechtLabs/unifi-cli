package filter

import (
	"strings"
	"unicode/utf8"
)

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

// containsText reports whether any text inside the value, at any depth,
// contains the lowercase needle.
func containsText(value any, needle string) bool {
	switch typed := value.(type) {
	case string:
		return containsFold(typed, needle)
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

// isASCII reports whether the text has no multi-byte characters, in which
// case it can be compared case-insensitively byte by byte.
func isASCII(text string) bool {
	for index := 0; index < len(text); index++ {
		if text[index] >= utf8.RuneSelf {
			return false
		}
	}

	return true
}

// lowerByte lowercases an ASCII letter.
func lowerByte(character byte) byte {
	if character >= 'A' && character <= 'Z' {
		return character + ('a' - 'A')
	}

	return character
}

// hasPrefixFold reports whether the text starts with the lowercase prefix,
// ignoring the case of the text.
func hasPrefixFold(text string, lowered string) bool {
	if !isASCII(text) || !isASCII(lowered) {
		return strings.HasPrefix(strings.ToLower(text), lowered)
	}

	return hasPrefixASCII(text, lowered)
}

// hasPrefixASCII is hasPrefixFold for texts known to be ASCII.
func hasPrefixASCII(text string, lowered string) bool {
	if len(text) < len(lowered) {
		return false
	}

	for index := 0; index < len(lowered); index++ {
		if lowerByte(text[index]) != lowered[index] {
			return false
		}
	}

	return true
}

// containsFold reports whether the text contains the lowercase needle,
// ignoring the case of the text.
func containsFold(text string, lowered string) bool {
	if !isASCII(text) || !isASCII(lowered) {
		return strings.Contains(strings.ToLower(text), lowered)
	}

	for start := 0; start+len(lowered) <= len(text); start++ {
		if hasPrefixASCII(text[start:], lowered) {
			return true
		}
	}

	return false
}

// compareFold orders the text against the lowercase other like
// strings.Compare, ignoring the case of the text.
func compareFold(text string, lowered string) int {
	if !isASCII(text) || !isASCII(lowered) {
		return strings.Compare(strings.ToLower(text), lowered)
	}

	for index := 0; index < len(text) && index < len(lowered); index++ {
		left := lowerByte(text[index])
		if left != lowered[index] {
			return compareNumbers(float64(left), float64(lowered[index]))
		}
	}

	return compareNumbers(float64(len(text)), float64(len(lowered)))
}
