package shell

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"sort"
	"strconv"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/secret"
)

// pathSeparator separates the segments of a field path.
const pathSeparator = "."

// edit is a configuration object being edited in a resource mode. Changes
// are staged in spec and reach the controller on commit.
type edit struct {
	descriptor resource.Descriptor

	// name is the object's name.
	name string

	// original is the object as stored on the controller. Its ID is empty
	// for an object that does not exist yet.
	original api.Manifest

	// spec is the staged configuration. It is the only place that holds
	// real secrets; everything shown is redacted.
	spec fields

	// changed caches whether spec differs from the stored configuration.
	// The prompt asks on every draw, so it is recomputed only by touch.
	changed bool
}

// newEdit starts an edit of an existing object, or of a new one when the
// manifest has no ID.
func newEdit(descriptor resource.Descriptor, name string, original api.Manifest) *edit {
	staged := fields(original.Spec).clone()
	if staged == nil {
		staged = fields{}
	}

	if original.Metadata.ID == "" && descriptor.NameField != "" {
		staged[descriptor.NameField] = name
	}

	return &edit{descriptor: descriptor, name: name, original: original, spec: staged}
}

// isNew reports whether the object does not exist on the controller yet.
func (current *edit) isNew() bool {
	return current.original.Metadata.ID == ""
}

// label returns the mode label of the edit, with a star while changes are
// staged.
func (current *edit) label() string {
	label := "config-" + modeWord(current.descriptor.Kind) + ":" + current.name
	if current.dirty() {
		label += "*"
	}

	return label
}

// dirty reports whether there is anything to commit: staged changes, or an
// object that does not exist yet.
func (current *edit) dirty() bool {
	return current.isNew() || current.changed
}

// touch recomputes whether the staged configuration differs from the
// stored one. Everything that modifies spec or original calls it.
func (current *edit) touch() {
	current.changed = len(current.changes()) > 0
}

// shownChanges returns the staged changes with secrets redacted, for
// everything that leaves the engine.
func (current *edit) shownChanges() []Change {
	staged := current.changes()

	converted := make([]manifest.Change, 0, len(staged))
	for _, change := range staged {
		converted = append(converted, manifest.Change{Path: change.Path, Old: change.Old, New: change.New})
	}

	shown := make([]Change, 0, len(staged))
	for _, change := range manifest.RedactChanges(converted) {
		shown = append(shown, Change{Path: change.Path, Old: change.Old, New: change.New, Secret: change.Secret})
	}

	return shown
}

// secretPath reports whether a dotted path names a secret field.
func secretPath(path string) bool {
	segments := strings.Split(path, pathSeparator)
	parent := ""

	if len(segments) > 1 {
		parent = segments[len(segments)-2]
	}

	return secret.IsKeyIn(segments[len(segments)-1], parent)
}

// shownValue renders a staged value the way it would be typed, redacted
// when the field is a secret.
func shownValue(path string, value any) string {
	if text, isText := value.(string); isText && text != "" && secretPath(path) {
		return manifest.Redacted
	}

	return formatValue(value)
}

// changes lists the fields that differ between the stored and the staged
// configuration, sorted by path.
func (current *edit) changes() []Change {
	before := fields(current.original.Spec).flatten("")
	after := current.spec.flatten("")

	paths := make([]string, 0, len(before)+len(after))
	for path := range before {
		paths = append(paths, path)
	}

	for path := range after {
		if _, seen := before[path]; !seen {
			paths = append(paths, path)
		}
	}

	sort.Strings(paths)

	changes := []Change{}

	for _, path := range paths {
		oldValue, hadOld := before[path]
		newValue, hasNew := after[path]

		if hadOld && hasNew && sameValue(oldValue, newValue) {
			continue
		}

		changes = append(changes, Change{Path: path, Old: oldValue, New: newValue})
	}

	return changes
}

// manifest returns the staged object as a manifest ready to send.
func (current *edit) manifest(site api.Site) api.Manifest {
	return api.Manifest{
		APIVersion: api.APIVersion,
		Kind:       current.descriptor.Kind,
		Metadata:   api.Metadata{Name: current.name, Site: site.Name, ID: current.original.Metadata.ID},
		Spec:       current.spec.clone(),
	}
}

// paths returns the leaf paths of the staged configuration, sorted.
func (current *edit) paths() []string {
	leaves := current.spec.flatten("")

	paths := make([]string, 0, len(leaves))
	for path := range leaves {
		paths = append(paths, path)
	}

	sort.Strings(paths)

	return paths
}

// fields is the spec of a configuration object: arbitrary JSON, addressed
// by dotted paths.
type fields map[string]any

// flatten returns the leaves of the tree keyed by their dotted path. Lists
// and empty objects are leaves.
func (tree fields) flatten(prefix string) map[string]any {
	leaves := map[string]any{}

	for key, value := range tree {
		path := key
		if prefix != "" {
			path = prefix + pathSeparator + key
		}

		if child, isMap := value.(map[string]any); isMap && len(child) > 0 {
			maps.Copy(leaves, fields(child).flatten(path))
			continue
		}

		leaves[path] = value
	}

	return leaves
}

// set stores a value at a dotted path, creating the objects on the way.
func (tree fields) set(path string, value any) humane.Error {
	segments := strings.Split(path, pathSeparator)
	current := tree

	for index, segment := range segments {
		if segment == "" {
			return humane.New(fmt.Sprintf("%q is not a valid field path.", path),
				"Use dotted names such as `ipv4Configuration.subnet`.")
		}

		if index == len(segments)-1 {
			current[segment] = value
			return nil
		}

		child, isMap := current[segment].(map[string]any)
		if !isMap {
			if existing, present := current[segment]; present && existing != nil {
				return humane.New(
					fmt.Sprintf("%q is a value, not an object, so %q cannot be set below it.", strings.Join(segments[:index+1], pathSeparator), path),
					"Run `show` to see the object's fields.")
			}

			child = map[string]any{}
			current[segment] = child
		}

		current = child
	}

	return nil
}

// unset removes the value at a dotted path and reports whether it was
// there.
func (tree fields) unset(path string) bool {
	segments := strings.Split(path, pathSeparator)
	current := tree

	for _, segment := range segments[:len(segments)-1] {
		child, isMap := current[segment].(map[string]any)
		if !isMap {
			return false
		}

		current = child
	}

	last := segments[len(segments)-1]
	if _, present := current[last]; !present {
		return false
	}

	delete(current, last)

	return true
}

// clone returns a deep copy of the tree; nil stays nil.
func (tree fields) clone() fields {
	if tree == nil {
		return nil
	}

	copied := make(fields, len(tree))

	for key, value := range tree {
		switch typed := value.(type) {
		case map[string]any:
			copied[key] = map[string]any(fields(typed).clone())
		case []any:
			copied[key] = cloneList(typed)
		default:
			copied[key] = value
		}
	}

	return copied
}

// cloneList returns a deep copy of a list.
func cloneList(list []any) []any {
	copied := make([]any, 0, len(list))

	for _, item := range list {
		switch typed := item.(type) {
		case map[string]any:
			copied = append(copied, map[string]any(fields(typed).clone()))
		case []any:
			copied = append(copied, cloneList(typed))
		default:
			copied = append(copied, item)
		}
	}

	return copied
}

// parseValue turns a typed word into a value: true and false become
// booleans, numbers become numbers, JSON lists and objects are decoded, and
// everything else, as well as anything in quotes, stays text.
func parseValue(text string, quoted bool) any {
	if quoted {
		return text
	}

	switch strings.ToLower(text) {
	case "true":
		return true
	case "false":
		return false
	case "null":
		return nil
	}

	if integer, parseErr := strconv.ParseInt(text, 10, 64); parseErr == nil {
		return integer
	}

	if number, parseErr := strconv.ParseFloat(text, 64); parseErr == nil {
		return number
	}

	if strings.HasPrefix(text, "[") || strings.HasPrefix(text, "{") {
		var decoded any
		if decodeErr := json.Unmarshal([]byte(text), &decoded); decodeErr == nil {
			return decoded
		}
	}

	return text
}

// formatValue renders a value the way it would be typed.
func formatValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return "(unset)"
	case string:
		return strconv.Quote(typed)
	case map[string]any, []any:
		encoded, encodeErr := json.Marshal(typed)
		if encodeErr == nil {
			return string(encoded)
		}
	}

	return fmt.Sprint(value)
}

// sameValue compares two values, treating numbers of different types with
// the same value as equal.
func sameValue(left, right any) bool {
	leftNumber, leftIsNumber := numberOf(left)
	rightNumber, rightIsNumber := numberOf(right)

	if leftIsNumber && rightIsNumber {
		return leftNumber == rightNumber
	}

	return reflect.DeepEqual(left, right)
}

// numberOf returns a value as a float when it is a number.
func numberOf(value any) (float64, bool) {
	switch typed := value.(type) {
	case int:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case float32:
		return float64(typed), true
	case float64:
		return typed, true
	}

	return 0, false
}
