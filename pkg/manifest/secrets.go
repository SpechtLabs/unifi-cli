package manifest

import (
	"fmt"
	"reflect"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
)

// Redacted stands in for a secret value wherever a manifest is shown. In a
// manifest that is applied it means "keep the value the controller has".
const Redacted = "<redacted>"

// IsSecretKey reports whether a field holds a secret, judged by its key and
// the key of the object it lives in. UniFi marks sensitive fields with an
// "x_" prefix (x_passphrase, x_secret, x_private_key); beyond that, any key
// that mentions a passphrase, password, secret, private or pre-shared key or
// token is secret, and so is a bare "key" inside a security or
// authentication object. User names are not secrets.
func IsSecretKey(key, parent string) bool {
	lowered := strings.ToLower(key)
	compact := strings.NewReplacer("_", "", "-", "").Replace(lowered)

	if strings.HasSuffix(compact, "username") || strings.HasSuffix(compact, "user") {
		return false
	}

	if strings.HasPrefix(lowered, "x_") {
		return true
	}

	for _, marker := range []string{"passphrase", "password", "secret", "privatekey", "preshared", "psk", "token"} {
		if strings.Contains(compact, marker) {
			return true
		}
	}

	return compact == "key" && isSecurityParent(parent)
}

// isSecurityParent reports whether an object's key says it holds
// credentials.
func isSecurityParent(parent string) bool {
	lowered := strings.ToLower(parent)

	for _, marker := range []string{"security", "auth", "credential", "radius", "wpa", "ssh", "vpn", "wireguard", "ipsec"} {
		if strings.Contains(lowered, marker) {
			return true
		}
	}

	return false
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

// redactValue redacts one value that lives under key inside parent.
func redactValue(value any, key, parent string) any {
	switch typed := value.(type) {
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

	return value
}

// RedactChanges returns field changes that are safe to show: a changed
// secret keeps its path but shows Redacted on both sides and is marked, and
// secrets nested in other values are redacted in place.
func RedactChanges(changes []Change) []Change {
	redacted := make([]Change, 0, len(changes))

	for _, change := range changes {
		key, parent := pathKeys(change.Path)

		_, oldIsText := change.Old.(string)
		_, newIsText := change.New.(string)

		change.Secret = IsSecretKey(key, parent) && (oldIsText || newIsText)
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
			"Export with `unifi export --show-secrets` to get manifests that carry their secrets; keep those files private.")
	}

	return restored, nil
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

// unredactList restores the items of a list, each from the item at the same
// position.
func unredactList(desired, actual []any, path string, missing *[]string) []any {
	restored := make([]any, 0, len(desired))

	for index, item := range desired {
		var counterpart any
		if index < len(actual) {
			counterpart = actual[index]
		}

		restored = append(restored, unredactValue(item, counterpart, fmt.Sprintf("%s[%d]", path, index), missing))
	}

	return restored
}

// quotedList joins quoted items with commas.
func quotedList(items []string) string {
	quoted := make([]string, 0, len(items))
	for _, item := range items {
		quoted = append(quoted, fmt.Sprintf("%q", item))
	}

	return strings.Join(quoted, ", ")
}
