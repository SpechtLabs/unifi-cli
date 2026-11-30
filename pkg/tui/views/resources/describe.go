package resources

import (
	"strings"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/keyvalue"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/status"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// Describe renders one object in full: a title with the kind, the envelope
// (site and ID), the spec with one section per larger nested object, and the
// status the controller manages itself.
// Labels are the spec's own field names and section titles their paths, so
// that every field can be addressed with `set --set` as shown.
func Describe(describeTheme theme.Theme, descriptor resource.Descriptor, manifest api.Manifest, width int, options Options) string {
	separator := describeTheme.Style(theme.ToneMuted).Render(" " + describeTheme.Glyphs.Separator + " ")
	heading := describeTheme.Title().Render(manifest.Metadata.Name) + separator +
		describeTheme.Style(theme.ToneMuted).Render(string(descriptor.Kind))

	badges := []string{heading}

	if systemDefined(manifest) {
		badges = append(badges, status.Badge(describeTheme, "system defined", theme.ToneInfo))
	}

	if descriptor.Internal() {
		badges = append(badges, status.Badge(describeTheme, "internal API", theme.ToneMuted))
	}

	envelope := []keyvalue.Pair{
		keyvalue.Item("Site", manifest.Metadata.Site),
		keyvalue.Toned("ID", manifest.Metadata.ID, theme.ToneMuted),
	}

	// The kinds people look at most are laid out in words; every other
	// kind lists its fields under the paths `set` takes. The complete
	// spec, as the controller spells it, is `--output yaml` either way.
	sections := curatedSections(describeTheme.Glyphs, descriptor, manifest, options)
	if sections == nil {
		sections = specSections(manifest.Spec, descriptor.NameField, pathReferences(descriptor, options))
		sections = appendSections(sections, "Status", "", statusFields(manifest.Status), nil)
	}

	body := keyvalue.New(describeTheme,
		keyvalue.WithPairs(envelope...),
		keyvalue.WithSections(sections...),
		keyvalue.WithWrap(true),
	).Render(width)

	return layout.Rows(1, layout.Flow(width, 2, badges...), body)
}

// systemDefined reports whether the controller created the object itself.
func systemDefined(manifest api.Manifest) bool {
	origin, _ := Lookup(manifest.Status, "metadata.origin")

	return origin == "SYSTEM_DEFINED"
}

// statusFields returns the status without the controller's bookkeeping,
// which the header already says in words.
func statusFields(fields map[string]any) map[string]any {
	shown := make(map[string]any, len(fields))

	for key, value := range fields {
		if key != "metadata" {
			shown[key] = value
		}
	}

	return shown
}

// pathReferences maps the spec paths that hold references to their
// identifier-to-name tables.
func pathReferences(descriptor resource.Descriptor, options Options) map[string]map[string]string {
	references := map[string]map[string]string{}

	for _, column := range descriptor.Columns {
		if names, resolved := options.References[column.Reference]; resolved {
			references[column.Path] = names
		}
	}

	return references
}

// inlineLeaves is the most fields a nested object may have to be listed
// inside its parent's section, with dotted labels, instead of getting a
// section of its own.
const inlineLeaves = 2

// specSections splits a spec into sections: one for its top-level fields and
// one per nested object that is large enough to deserve its own, titled by
// its path. A section's title and a label joined by a dot always give the
// field's full path.
func specSections(spec map[string]any, nameField string, references map[string]map[string]string) []keyvalue.Section {
	top := make(map[string]any, len(spec))

	for key, value := range spec {
		if key != nameField {
			top[key] = value
		}
	}

	return appendSections(nil, "Spec", "", top, references)
}

// appendSections adds the section of an object, then those of its larger
// nested objects.
func appendSections(sections []keyvalue.Section, title, path string, object map[string]any, references map[string]map[string]string) []keyvalue.Section {
	section := keyvalue.Section{Title: title}
	deferred := []string{}

	for _, key := range sortedKeys(object) {
		fullPath := joinPath(path, key)

		child, isObject := object[key].(map[string]any)

		switch {
		case isObject && leafCount(child) > inlineLeaves:
			deferred = append(deferred, key)
		case isObject && len(child) > 0:
			section.Pairs = append(section.Pairs, flatten(key, fullPath, child, references)...)
		default:
			section.Pairs = append(section.Pairs, pair(key, fullPath, object[key], references))
		}
	}

	if len(section.Pairs) > 0 {
		sections = append(sections, section)
	}

	for _, key := range deferred {
		fullPath := joinPath(path, key)
		sections = appendSections(sections, fullPath, fullPath, object[key].(map[string]any), references)
	}

	return sections
}

// joinPath appends a key to a dotted path.
func joinPath(path, key string) string {
	if path == "" {
		return key
	}

	return path + "." + key
}

// leafCount counts the fields of an object, descending into nested objects.
func leafCount(object map[string]any) int {
	count := 0

	for _, value := range object {
		if child, isObject := value.(map[string]any); isObject && len(child) > 0 {
			count += leafCount(child)
			continue
		}

		count++
	}

	return count
}

// flatten lists the fields of a small nested object with dotted labels.
func flatten(label, path string, object map[string]any, references map[string]map[string]string) []keyvalue.Pair {
	pairs := []keyvalue.Pair{}

	for _, key := range sortedKeys(object) {
		childLabel, childPath := label+"."+key, path+"."+key

		if child, isObject := object[key].(map[string]any); isObject && len(child) > 0 {
			pairs = append(pairs, flatten(childLabel, childPath, child, references)...)
			continue
		}

		pairs = append(pairs, pair(childLabel, childPath, object[key], references))
	}

	return pairs
}

// pair renders one field. path is the field's full path inside the spec.
func pair(label, path string, value any, references map[string]map[string]string) keyvalue.Pair {
	switch typed := value.(type) {
	case bool:
		return keyvalue.Toned(label, Compact(typed), boolTone(typed, false))
	case []any:
		return keyvalue.Item(label, listText(typed, references[path]))
	case string:
		if name, known := references[path][typed]; known {
			return keyvalue.Item(label, name+" ("+typed+")")
		}

		return keyvalue.Toned(label, typed, wordTone(typed))
	}

	return keyvalue.Item(label, Compact(value))
}

// listText renders a list for the detail view: scalars comma-joined, objects
// one per line.
func listText(items []any, names map[string]string) string {
	texts := make([]string, 0, len(items))
	separator := ", "

	for _, item := range items {
		if _, isObject := item.(map[string]any); isObject {
			separator = "\n"
		}

		text := Compact(item)
		if name, known := names[text]; known {
			text = name
		}

		texts = append(texts, text)
	}

	return strings.Join(texts, separator)
}
