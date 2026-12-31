package unifi

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// configuration returns the part of an object that belongs in a manifest:
// all of it, or the configurable fields of a kind that names them, with its
// keyed lists as maps.
func configuration(descriptor resource.Descriptor, object document) document {
	if len(descriptor.Configurable) == 0 {
		return maps.Clone(object)
	}

	spec := document{}

	for _, field := range descriptor.Configurable {
		value, present := object[field]
		if !present {
			continue
		}

		if key, keyed := descriptor.KeyedLists[field]; keyed {
			value = keyedEntries(value, key)
		}

		spec[field] = value
	}

	return spec
}

// keyedEntries turns a list of entries into a map by the entries' key field.
// A value that is not such a list is returned as it is, so that nothing the
// controller sends disappears.
func keyedEntries(value any, key string) any {
	list, isList := value.([]any)
	if !isList {
		return value
	}

	entries := make(map[string]any, len(list))

	for _, item := range list {
		entry, isObject := item.(map[string]any)
		if !isObject || fieldText(entry[key]) == "" {
			return value
		}

		name := fieldText(entry[key])
		if _, taken := entries[name]; taken {
			return value
		}

		fields := maps.Clone(entry)
		delete(fields, key)
		entries[name] = fields
	}

	return entries
}

// updateConfigurable updates an object of a kind that is mostly observed
// state. It reads the object again and sends only the fields that differ from
// it. The controller replaces a list as a whole, so a keyed list that changes is
// sent complete.
func (client *Client) updateConfigurable(ctx context.Context, site api.Site, descriptor resource.Descriptor, manifest api.Manifest) (api.Manifest, humane.Error) {
	// What is read here is written back, so it must not be a remembered
	// response.
	client.transport.Invalidate()

	id := manifest.Metadata.ID

	current, readErr := client.getObject(ctx, site, descriptor, id)
	if readErr != nil {
		return api.Manifest{}, humane.Wrap(readErr, fmt.Sprintf("The current state of the %s %q cannot be read.", descriptor.Singular, manifest.Metadata.Name),
			fmt.Sprintf("Run `unifi %s get` to check that it still exists.", descriptor.Command))
	}

	body, bodyErr := changedFields(descriptor, manifest, current)
	if bodyErr != nil {
		return api.Manifest{}, bodyErr
	}

	if len(body) == 0 {
		return toManifest(site, descriptor, current), nil
	}

	path := collectionPath(site, descriptor) + "/" + url.PathEscape(id)
	if _, writeErr := client.write(ctx, descriptor, http.MethodPut, path, body); writeErr != nil {
		return api.Manifest{}, humane.Wrap(writeErr, fmt.Sprintf("The %s %q cannot be updated.", descriptor.Singular, manifest.Metadata.Name),
			fmt.Sprintf("Compare the manifest with the current object from `unifi export %s`.", descriptor.Plural),
			"Check that the API key belongs to an administrator with write access.")
	}

	stored := maps.Clone(current)
	maps.Copy(stored, body)

	return toManifest(site, descriptor, stored), nil
}

// changedFields returns the configurable fields of a manifest that differ
// from the current object, in the shape the controller takes. The manifest is
// the complete configuration: planning has already laid a partial one over
// what the controller has.
func changedFields(descriptor resource.Descriptor, manifest api.Manifest, current document) (document, humane.Error) {
	desired := requestBody(descriptor, manifest)
	actual := configuration(descriptor, current)
	body := document{}

	// An update that leaves a field out keeps its value, so a removal would
	// be reported as done without having happened.
	for _, field := range slices.Sorted(maps.Keys(actual)) {
		if _, present := desired[field]; !present {
			return nil, humane.New(fmt.Sprintf("The field %q of the %s %q cannot be removed.", field, descriptor.Singular, manifest.Metadata.Name),
				"Set it to the value it should have instead.")
		}
	}

	for _, field := range slices.Sorted(maps.Keys(desired)) {
		if !slices.Contains(descriptor.Configurable, field) || sameValue(desired[field], actual[field]) {
			continue
		}

		key, keyed := descriptor.KeyedLists[field]
		if !keyed {
			body[field] = desired[field]

			continue
		}

		list, listErr := entryList(keyedField{name: field, key: key}, desired[field], current)
		if listErr != nil {
			return nil, humane.Wrap(listErr, fmt.Sprintf("The field %q of the %s %q cannot be written.", field, descriptor.Singular, manifest.Metadata.Name),
				fmt.Sprintf("Compare the manifest with `unifi export %s`.", descriptor.Plural))
		}

		body[field] = list
	}

	return body, nil
}

// keyedField names a keyed list and the field that identifies its entries.
type keyedField struct {
	name string
	key  string
}

// tables maps each list of overrides to the list of what it overrides. An
// entry may be added for anything in the table, and removing one returns it to
// its defaults. Other keyed lists have a fixed set of entries.
func tables() map[string]string {
	return map[string]string{fieldPortOverrides: "port_table", "outlet_overrides": "outlet_table"}
}

// entryList turns the entries of a manifest back into the list the controller
// takes. Entries it already has keep their place; new ones follow in the order
// of their keys.
func entryList(field keyedField, desired any, current document) ([]any, humane.Error) {
	wanted, isMap := desired.(map[string]any)
	if !isMap {
		return nil, humane.New(fmt.Sprintf("%q is not a map of entries.", field.name),
			fmt.Sprintf("Write it as a map from %s to the entry's fields.", field.key))
	}

	existing, _ := current[field.name].([]any)
	table, extendable := tables()[field.name]
	list := make([]any, 0, len(wanted))
	placed := map[string]bool{}

	for _, item := range existing {
		entry, _ := item.(map[string]any)
		name := fieldText(entry[field.key])

		value, kept := wanted[name]
		if !kept {
			if extendable {
				continue
			}

			return nil, humane.New(fmt.Sprintf("The entry %q cannot be removed from %q.", name, field.name),
				"Keep the entry and change its fields instead.")
		}

		written, entryErr := listEntry(field, name, value, entry[field.key])
		if entryErr != nil {
			return nil, entryErr
		}

		list = append(list, written)
		placed[name] = true
	}

	added := maps.Clone(wanted)
	maps.DeleteFunc(added, func(name string, _ any) bool { return placed[name] })

	available, _ := current[table].([]any)

	newEntries, addErr := addedEntries(field, added, available)
	if addErr != nil {
		return nil, addErr
	}

	return append(list, newEntries...), nil
}

// addedEntries builds the entries the controller's list does not have yet, in
// the order of their keys. available is the table of what can have one.
func addedEntries(field keyedField, added map[string]any, available []any) ([]any, humane.Error) {
	list := make([]any, 0, len(added))

	for _, name := range slices.SortedFunc(maps.Keys(added), compareKeys) {
		identifier := identifierIn(available, field.key, name)
		if identifier == nil {
			return nil, humane.New(fmt.Sprintf("The device has no %s %q for %q.", field.key, name, field.name),
				"List the ports of a device with `unifi ports get <device>`; `unifi export devices` shows its other entries.")
		}

		written, entryErr := listEntry(field, name, added[name], identifier)
		if entryErr != nil {
			return nil, entryErr
		}

		list = append(list, written)
	}

	return list, nil
}

// listEntry builds one entry of a list, with its identifier as the controller
// spells it.
func listEntry(field keyedField, name string, value, identifier any) (map[string]any, humane.Error) {
	stated, isObject := value.(map[string]any)
	if !isObject {
		return nil, humane.New(fmt.Sprintf("The entry %q of %q is not an object.", name, field.name),
			"Write the entry's fields below its key.")
	}

	entry := maps.Clone(stated)
	if entry == nil {
		entry = map[string]any{}
	}

	entry[field.key] = identifier

	return entry, nil
}

// identifierIn returns the identifier of the item called name, or nil when the
// list has no such item.
func identifierIn(items []any, key, name string) any {
	for _, item := range items {
		object, isObject := item.(map[string]any)
		if isObject && fieldText(object[key]) == name {
			return object[key]
		}
	}

	return nil
}

// compareKeys orders entry keys: numbers by value, everything else as text.
func compareKeys(left, right string) int {
	if len(left) != len(right) && isNumber(left) && isNumber(right) {
		return len(left) - len(right)
	}

	switch {
	case left < right:
		return -1
	case left > right:
		return 1
	}

	return 0
}

// isNumber reports whether text consists of digits.
func isNumber(text string) bool {
	return text != "" && !slices.ContainsFunc([]rune(text), func(char rune) bool { return char < '0' || char > '9' })
}

// sameValue compares two values as JSON, so that a number read from a
// manifest equals the same number read from the controller.
func sameValue(left, right any) bool {
	return reflect.DeepEqual(viaJSON(left), viaJSON(right))
}

// viaJSON returns a value as decoding its JSON yields it, or the value itself
// when it has none.
func viaJSON(value any) any {
	encoded, encodeErr := json.Marshal(value)
	if encodeErr != nil {
		return value
	}

	var decoded any
	if decodeErr := json.Unmarshal(encoded, &decoded); decodeErr != nil {
		return value
	}

	return decoded
}
