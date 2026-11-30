package manifest

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// The classes of scalar values a type check tells apart. Whole and
// fractional numbers are one class.
const (
	classText    = "text"
	classNumber  = "a number"
	classBoolean = "true or false"
)

// CheckTypes compares the scalar fields of a desired spec with a reference
// spec of the same kind: the object as the controller has it, or another
// object of the kind. Without a schema it is the check that is cheap and
// safe: a field that holds a number there cannot take text here. Fields the
// reference does not have are not checked. label names the object in the
// error.
func CheckTypes(desired, reference map[string]any, label string) humane.Error {
	path, want, got := typeMismatch("", normalizeMap(desired), normalizeMap(reference))
	if path == "" {
		return nil
	}

	return humane.New(
		fmt.Sprintf("The field %q of the %s is %s, but the controller keeps %s there.", path, label, got, want),
		fmt.Sprintf("Change %q to %s.", path, want),
		"Compare the field with an existing object: `get <name> --output yaml` shows every field with its value.")
}

// typeMismatch returns the path of the first field whose class differs from
// the reference's, with the expected and the actual class.
func typeMismatch(prefix string, desired, reference map[string]any) (path, want, got string) {
	for _, key := range sortedKeys(desired) {
		fieldPath := key
		if prefix != "" {
			fieldPath = prefix + "." + key
		}

		desiredMap, desiredIsMap := desired[key].(map[string]any)
		referenceMap, referenceIsMap := reference[key].(map[string]any)

		if desiredIsMap && referenceIsMap {
			if path, want, got = typeMismatch(fieldPath, desiredMap, referenceMap); path != "" {
				return path, want, got
			}

			continue
		}

		want, got = classOf(reference[key]), classOf(desired[key])
		if want != "" && got != "" && want != got {
			return fieldPath, want, got
		}
	}

	return "", "", ""
}

// classOf returns the class of a scalar, or "" for anything else.
func classOf(value any) string {
	switch value.(type) {
	case string:
		return classText
	case bool:
		return classBoolean
	case int, int64, uint64, float64:
		return classNumber
	}

	return ""
}
