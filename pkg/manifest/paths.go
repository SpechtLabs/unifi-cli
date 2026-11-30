package manifest

import (
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// Lookup returns the value at a dotted path of a spec, such as
// "ipv4Configuration.subnet", and whether the path exists. The empty path
// does not exist.
func Lookup(spec map[string]any, path string) (any, bool) {
	if path == "" {
		return nil, false
	}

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

// Set stores a value at a dotted path of a spec, creating the objects on the
// way. It fails for a path with an empty segment and for one that leads
// through a field that holds a value instead of an object.
func Set(spec map[string]any, path string, value any) humane.Error {
	segments := strings.Split(path, ".")
	if slices.Contains(segments, "") {
		return humane.New(fmt.Sprintf("%q is not a field path.", path),
			"Separate nested fields with single dots, for example `ipv4Configuration.subnet`.")
	}

	current := spec

	for index, segment := range segments[:len(segments)-1] {
		child, present := current[segment]
		if !present || child == nil {
			created := map[string]any{}
			current[segment] = created
			current = created

			continue
		}

		object, isObject := child.(map[string]any)
		if !isObject {
			parent := strings.Join(segments[:index+1], ".")

			advice := []string{"Check the path against the object's fields with `get <name> --output yaml`."}

			// Replacing the whole field on the command line is no advice
			// where that would put a secret there.
			if slices.ContainsFunc(segments, func(segment string) bool { return IsSecretKey(segment, "") }) {
				advice = append(advice, "Change it in your editor with `edit`, or in a manifest with `unifi apply`.")
			} else {
				advice = append(advice, fmt.Sprintf("Replace the whole field with `--set %s=<value>`.", parent))
			}

			return humane.New(
				fmt.Sprintf("The field %q holds a value, not an object, so %q cannot be set inside it.", parent, path),
				advice...)
		}

		current = object
	}

	current[segments[len(segments)-1]] = value

	return nil
}

// Unset removes the field at a dotted path of a spec and reports whether it
// existed.
func Unset(spec map[string]any, path string) bool {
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

// Paths returns the dotted paths of every leaf of a spec, sorted. A leaf is
// a field that holds anything but a non-empty object; lists are leaves.
func Paths(spec map[string]any) []string {
	paths := appendPaths(nil, "", spec)
	slices.Sort(paths)

	return paths
}

// appendPaths collects the leaf paths below a prefix.
func appendPaths(paths []string, prefix string, tree map[string]any) []string {
	for key, value := range tree {
		path := key
		if prefix != "" {
			path = prefix + "." + key
		}

		if object, isObject := value.(map[string]any); isObject && len(object) > 0 {
			paths = appendPaths(paths, path, object)
			continue
		}

		paths = append(paths, path)
	}

	return paths
}
