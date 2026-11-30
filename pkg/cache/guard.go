package cache

import (
	"encoding/json"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/secret"
)

// SecretMatcher reports whether a field holds a secret, judged by its key
// and the key of the object it lives in.
type SecretMatcher func(key, parent string) bool

// LooksSecret is the default SecretMatcher. It is secret.IsKeyIn, the
// classifier all of unifi-cli shares: see pkg/secret for the rules.
func LooksSecret(key, parent string) bool {
	return secret.IsKeyIn(key, parent)
}

// Guard encodes a value as JSON for storing, and refuses it when a field
// that matcher takes for a secret holds a value. A secret field that is
// empty, null or false is harmless and passes. A nil matcher means
// LooksSecret.
func Guard(value any, matcher SecretMatcher) ([]byte, humane.Error) {
	if matcher == nil {
		matcher = LooksSecret
	}

	encoded, encodeErr := json.Marshal(value)
	if encodeErr != nil {
		return nil, humane.Wrap(encodeErr, "The value cannot be cached because it does not encode as JSON.",
			"Cache plain data: structs, maps, slices, strings and numbers.")
	}

	var decoded any
	if decodeErr := json.Unmarshal(encoded, &decoded); decodeErr != nil {
		return nil, humane.Wrap(decodeErr, "The value cannot be cached because its JSON does not decode.",
			"Report this as a unifi-cli bug.")
	}

	if field := secretField(decoded, "", matcher); field != "" {
		return nil, humane.Wrap(SecretError{Field: field},
			"The value was not cached because it carries a secret.",
			"Secrets belong in the credential store only: remove the field from what is cached.")
	}

	return encoded, nil
}

// secretField returns the path of the first field that holds a secret, or
// "" when there is none.
func secretField(node any, path string, matcher SecretMatcher) string {
	switch typed := node.(type) {
	case []any:
		for _, element := range typed {
			if field := secretField(element, path, matcher); field != "" {
				return field
			}
		}
	case map[string]any:
		return secretKey(typed, path, matcher)
	}

	return ""
}

// secretKey looks for a secret among the fields of an object and below
// them. The fields are walked in key order so that the answer is stable.
func secretKey(object map[string]any, path string, matcher SecretMatcher) string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	// The object's own key is the parent of its fields.
	parent := path
	if _, last, nested := strings.CutLast(path, "."); nested {
		parent = last
	}

	for _, key := range keys {
		fieldPath := key
		if path != "" {
			fieldPath = path + "." + key
		}

		if matcher(key, parent) && holdsValue(object[key]) {
			return fieldPath
		}

		if field := secretField(object[key], fieldPath, matcher); field != "" {
			return field
		}
	}

	return ""
}

// holdsValue reports whether a JSON value is more than nothing.
func holdsValue(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case string:
		return typed != ""
	case bool:
		return typed
	case []any:
		return len(typed) > 0
	case map[string]any:
		return len(typed) > 0
	}

	return true
}
