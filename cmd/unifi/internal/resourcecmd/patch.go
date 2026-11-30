package resourcecmd

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.yaml.in/yaml/v4"
)

// assignment is one `path=value` of --set.
type assignment struct {
	// path is the dotted spec path.
	path string

	// value is the value parsed as a YAML scalar, list or object.
	value any

	// raw is the value as typed.
	raw string
}

// parseAssignments parses the values of --set.
func parseAssignments(expressions []string) ([]assignment, humane.Error) {
	assignments := make([]assignment, 0, len(expressions))

	for _, expression := range expressions {
		path, raw, found := strings.Cut(expression, "=")
		path = strings.TrimSpace(path)

		if !found || path == "" {
			return nil, humane.New(fmt.Sprintf("%q is not a field assignment.", expression),
				"Write assignments as `--set path=value`, for example `--set vlanId=20`.",
				"Address nested fields with dots, for example `--set ipv4Configuration.subnet=192.168.20.0/24`.")
		}

		assignments = append(assignments, assignment{path: path, value: parseValue(raw), raw: raw})
	}

	return assignments, nil
}

// parseValue reads a value the way YAML would: 20 is a number, true a
// boolean, [a, b] a list and {a: 1} an object. Anything YAML cannot read, and
// the empty value, is text.
func parseValue(raw string) any {
	if strings.TrimSpace(raw) == "" {
		return ""
	}

	var parsed any
	if yaml.Unmarshal([]byte(raw), &parsed) != nil || parsed == nil {
		return raw
	}

	return parsed
}

// apply sets the assignment in a spec. When the field already holds text, a
// value that merely looks like a number or a boolean stays text: the
// controller's internal API keeps ports and similar values as strings, and
// `--set dst_port=8443` must not turn one into a number.
func (assignment assignment) apply(spec map[string]any) humane.Error {
	value := assignment.value

	if current, present := lookupPath(spec, assignment.path); present {
		if _, isText := current.(string); isText && isScalar(value) {
			value = assignment.raw
		}
	}

	return setPath(spec, assignment.path, value)
}

// isScalar reports whether a parsed value is a number or a boolean.
func isScalar(value any) bool {
	switch value.(type) {
	case int, int64, uint64, float64, bool:
		return true
	}

	return false
}

// lookupPath returns the value at a dotted path and whether it exists.
func lookupPath(spec map[string]any, path string) (any, bool) {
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

// setPath sets the value at a dotted path, creating the objects on the way.
func setPath(spec map[string]any, path string, value any) humane.Error {
	segments := strings.Split(path, ".")
	current := spec

	for index, segment := range segments[:len(segments)-1] {
		if segment == "" {
			return invalidPath(path)
		}

		child, present := current[segment]
		if !present || child == nil {
			created := map[string]any{}
			current[segment] = created
			current = created

			continue
		}

		object, isObject := child.(map[string]any)
		if !isObject {
			return humane.New(
				fmt.Sprintf("The field %q holds a value, not an object, so %q cannot be set inside it.", strings.Join(segments[:index+1], "."), path),
				"Check the path against the object's fields with `describe`.",
				fmt.Sprintf("Replace the whole field with `--set %s=<value>`.", strings.Join(segments[:index+1], ".")))
		}

		current = object
	}

	last := segments[len(segments)-1]
	if last == "" {
		return invalidPath(path)
	}

	current[last] = value

	return nil
}

// unsetPath removes the field at a dotted path and reports whether it
// existed.
func unsetPath(spec map[string]any, path string) bool {
	segments := strings.Split(path, ".")
	current := spec

	for _, segment := range segments[:len(segments)-1] {
		object, isObject := current[segment].(map[string]any)
		if !isObject {
			return false
		}

		current = object
	}

	last := segments[len(segments)-1]
	if _, present := current[last]; !present {
		return false
	}

	delete(current, last)

	return true
}

// invalidPath explains a malformed spec path.
func invalidPath(path string) humane.Error {
	return humane.New(fmt.Sprintf("%q is not a field path.", path),
		"Separate nested fields with single dots, for example `ipv4Configuration.subnet`.")
}
