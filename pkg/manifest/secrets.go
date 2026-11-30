package manifest

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/secret"
)

// Redacted stands in for a secret value wherever a manifest is shown. In a
// manifest that is applied it means "keep the value the controller has".
const Redacted = "<redacted>"

// IsSecretKey reports whether a field holds a secret, judged by its key and
// the key of the object it lives in. The decision is the shared classifier's,
// pkg/secret, so that manifests, the log and every view agree on what a
// secret is.
func IsSecretKey(key, parent string) bool {
	return secret.IsKeyIn(key, parent)
}

// Redact returns a deep copy of a spec with every secret replaced by
// Redacted. Only text is redacted: a switch such as
// x_ssh_auth_password_enabled gives nothing away. Empty secrets stay empty,
// which shows that none is set.
func Redact(spec map[string]any) map[string]any {
	if spec == nil {
		return nil
	}

	redacted, _ := redactValue(spec, "", "").(map[string]any)

	return redacted
}

// RedactManifest returns a manifest whose spec and status are redacted.
func RedactManifest(document api.Manifest) api.Manifest {
	document.Spec = Redact(document.Spec)
	document.Status = Redact(document.Status)

	return document
}

// RedactManifests redacts every manifest of a list.
func RedactManifests(documents []api.Manifest) []api.Manifest {
	redacted := make([]api.Manifest, 0, len(documents))
	for _, document := range documents {
		redacted = append(redacted, RedactManifest(document))
	}

	return redacted
}

// redactValue redacts one value that lives under key inside parent. A
// secret is redacted whatever its type: a numeric PIN gives away as much as
// a textual one.
func redactValue(value any, key, parent string) any {
	switch typed := value.(type) {
	case nil:
		return nil
	case string:
		if typed != "" && IsSecretKey(key, parent) {
			return Redacted
		}

		return typed
	case map[string]any:
		copied := make(map[string]any, len(typed))
		for childKey, child := range typed {
			copied[childKey] = redactValue(child, childKey, key)
		}

		return copied
	case []any:
		copied := make([]any, 0, len(typed))
		// The items of a list stand where the list stands: a list of
		// secrets is as secret as one, and objects in it keep the list's
		// key as their parent.
		for _, item := range typed {
			copied = append(copied, redactValue(item, key, parent))
		}

		return copied
	}

	if IsSecretKey(key, parent) {
		return Redacted
	}

	return value
}

// RedactChanges returns field changes that are safe to show: a changed
// secret keeps its path but shows Redacted on both sides and is marked, and
// secrets nested in other values are redacted in place.
func RedactChanges(changes []Change) []Change {
	redacted := make([]Change, 0, len(changes))

	for _, change := range changes {
		key, parent := pathKeys(change.Path)

		change.Secret = IsSecretKey(key, parent) && (isScalar(change.Old) || isScalar(change.New))
		change.Old = redactValue(change.Old, key, parent)
		change.New = redactValue(change.New, key, parent)

		// A change that only differs in a nested secret looks the same on
		// both sides once redacted; the mark says that it is one.
		if change.Old != nil && reflect.DeepEqual(change.Old, change.New) {
			change.Secret = true
		}

		redacted = append(redacted, change)
	}

	return redacted
}

// pathKeys returns the last key of a dotted path and the key before it.
func pathKeys(path string) (key, parent string) {
	segments := strings.Split(path, ".")
	key = segments[len(segments)-1]

	if len(segments) > 1 {
		parent = segments[len(segments)-2]
	}

	return key, parent
}

// Unredact returns a copy of desired in which every Redacted value is
// replaced by the value actual holds in the same place, so that a redacted
// manifest keeps the controller's secrets. It fails for a Redacted value
// that actual has no counterpart for: a secret unifi-cli cannot know. label
// names the object in the error.
func Unredact(desired, actual map[string]any, label string) (map[string]any, humane.Error) {
	missing := []string{}

	restored, _ := unredactValue(desired, actual, "", &missing).(map[string]any)

	if len(missing) > 0 {
		return nil, humane.New(
			fmt.Sprintf("The %s leaves %s redacted, and the controller has no value to keep for it.", label, quotedList(missing)),
			fmt.Sprintf("Replace %q with the real value in the manifest.", Redacted),
			"In a list, a redacted value is kept only for an item the controller already has, matched by its ip, host, name, id and port.",
			"Export with `unifi export --show-secrets` to get manifests that carry their secrets; keep those files private.")
	}

	return restored, nil
}

// isScalar reports whether a value is text, a number or a boolean.
func isScalar(value any) bool {
	switch value.(type) {
	case string, bool, int, int64, uint64, float64:
		return true
	}

	return false
}

// unredactValue restores one value from its counterpart.
func unredactValue(desired, actual any, path string, missing *[]string) any {
	switch typed := desired.(type) {
	case string:
		if typed != Redacted {
			return typed
		}

		if actual == nil {
			*missing = append(*missing, path)
		}

		return actual
	case map[string]any:
		counterpart, _ := actual.(map[string]any)

		return unredactObject(typed, counterpart, path, missing)
	case []any:
		counterpart, _ := actual.([]any)

		return unredactList(typed, counterpart, path, missing)
	}

	return desired
}

// unredactObject restores the fields of an object.
func unredactObject(desired, actual map[string]any, path string, missing *[]string) map[string]any {
	restored := make(map[string]any, len(desired))

	for key, value := range desired {
		childPath := key
		if path != "" {
			childPath = path + "." + key
		}

		restored[key] = unredactValue(value, actual[key], childPath, missing)
	}

	return restored
}

// unredactList restores the items of a list. An item that holds a redacted
// value takes it from the item of the controller's list that is the same
// thing, not merely in the same place: removing or reordering RADIUS
// servers must not hand one server another's secret. Items are told apart
// by their identity fields; a list whose items have none is matched by
// position, and only while both lists have the same length. An item that
// cannot be matched to exactly one counterpart is reported as missing.
func unredactList(desired, actual []any, path string, missing *[]string) []any {
	restored := make([]any, 0, len(desired))

	for index, item := range desired {
		itemPath := fmt.Sprintf("%s[%d]", path, index)

		if !holdsRedacted(item) {
			restored = append(restored, item)
			continue
		}

		restored = append(restored, unredactValue(item, counterpartOf(item, index, desired, actual), itemPath, missing))
	}

	return restored
}

// identityFields are the fields that say which thing an item of a list is.
// It is an immutable table.
var identityFields = []string{"id", "_id", "name", "host", "ip"}

// portField tells apart items that share their identity fields, such as two
// servers on one address. On its own it identifies an item that has nothing
// else.
const portField = "port"

// itemIdentity returns what identifies an item of a list by the given
// fields, or "" for an item that has none of them.
func itemIdentity(item any, fields ...string) string {
	object, isObject := item.(map[string]any)
	if !isObject {
		return ""
	}

	parts := []string{}

	for _, field := range fields {
		if value, present := object[field]; present && value != nil && value != Redacted {
			parts = append(parts, field+"="+fmt.Sprint(normalize(value)))
		}
	}

	return strings.Join(parts, "\x1f")
}

// counterpartOf returns the item of the controller's list that a desired
// item means, or nil when there is none or more than one.
func counterpartOf(item any, index int, desired, actual []any) any {
	fields := identityFields
	if itemIdentity(item, fields...) == "" {
		fields = []string{portField}
	}

	identity := itemIdentity(item, fields...)
	if identity == "" {
		// Nothing tells the items apart: only an unchanged shape lets
		// the position speak.
		if len(desired) == len(actual) {
			return actual[index]
		}

		return nil
	}

	candidates := sameIdentity(actual, identity, fields)
	if len(candidates) > 1 {
		// Several items share the identity; the port decides, so that a
		// changed port is still followed where the identity is unique.
		withPort := append(slices.Clone(fields), portField)
		candidates = sameIdentity(candidates, itemIdentity(item, withPort...), withPort)
	}

	if len(candidates) != 1 {
		return nil
	}

	return candidates[0]
}

// sameIdentity returns the items that have the given identity.
func sameIdentity(items []any, identity string, fields []string) []any {
	matching := []any{}

	for _, candidate := range items {
		if itemIdentity(candidate, fields...) == identity {
			matching = append(matching, candidate)
		}
	}

	return matching
}

// holdsRedacted reports whether a value is, or contains, a redacted value.
func holdsRedacted(value any) bool {
	switch typed := value.(type) {
	case string:
		return typed == Redacted
	case map[string]any:
		for _, child := range typed {
			if holdsRedacted(child) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(typed, holdsRedacted)
	}

	return false
}

// quotedList joins quoted items with commas.
func quotedList(items []string) string {
	quoted := make([]string, 0, len(items))
	for _, item := range items {
		quoted = append(quoted, fmt.Sprintf("%q", item))
	}

	return strings.Join(quoted, ", ")
}
