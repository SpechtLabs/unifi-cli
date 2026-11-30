package resources

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// unknownReference stands in for a reference whose object could not be found.
const unknownReference = "unknown"

// maxListItems is how many items of a list a table cell shows before it
// summarizes the rest as "+N".
const maxListItems = 3

// Lookup returns the value at a dotted path inside a spec, and whether the
// path exists.
func Lookup(spec map[string]any, path string) (any, bool) {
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

// Compact renders a spec value on one line: scalars as they are written in
// YAML, lists comma-joined, and objects by their distinguishing fields. A
// missing value renders as the empty string.
func Compact(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		return strconv.FormatBool(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case []any:
		items := make([]string, 0, len(typed))
		for _, item := range typed {
			items = append(items, Compact(item))
		}

		return strings.Join(items, ", ")
	case map[string]any:
		return compactObject(typed)
	}

	return fmt.Sprint(value)
}

// compactObject renders a nested object on one line. The shapes UniFi uses
// inside lists read naturally: {type, value} as the value, {start, stop} as a
// range and {ip, port} as an endpoint; everything else as key=value pairs.
func compactObject(object map[string]any) string {
	fields := make(map[string]any, len(object))

	// A one-line summary says what an object is, not that it carries a
	// secret: redacted fields are left out, so a RADIUS server with a
	// shared secret still reads as its endpoint.
	for key, value := range object {
		if (key != "type" || len(object) == 1) && value != manifest.Redacted {
			fields[key] = value
		}
	}

	keys := sortedKeys(fields)

	switch {
	case len(keys) == 0:
		return Compact(object["type"])
	case len(keys) == 1:
		return Compact(fields[keys[0]])
	case slices.Equal(keys, []string{"start", "stop"}):
		return Compact(fields["start"]) + "-" + Compact(fields["stop"])
	case slices.Equal(keys, []string{"ip", "port"}):
		return Compact(fields["ip"]) + ":" + Compact(fields["port"])
	case slices.Equal(keys, []string{"host", "port"}):
		return Compact(fields["host"]) + ":" + Compact(fields["port"])
	}

	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, key+"="+Compact(fields[key]))
	}

	return strings.Join(pairs, " ")
}

// withoutSecrets returns an object of a list without its secret fields. A
// table cell summarizes: a RADIUS server reads as its endpoint there, and
// that it has a shared secret is left to `describe`.
func withoutSecrets(item any) any {
	object, isObject := item.(map[string]any)
	if !isObject {
		return item
	}

	kept := make(map[string]any, len(object))

	for key, value := range object {
		if !manifest.IsSecretKey(key, "") {
			kept[key] = value
		}
	}

	return kept
}

// sortedKeys returns the keys of an object in sorted order.
func sortedKeys(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return keys
}

// boolTone returns the tone of a boolean: the affirmative value stands out,
// the other recedes. Inverted booleans, such as "blocked", warn when true.
func boolTone(value, inverted bool) theme.Tone {
	switch {
	case value && inverted:
		return theme.ToneDanger
	case value:
		return theme.ToneSuccess
	}

	return theme.ToneMuted
}

// wordTone colors the well-known verdicts of firewall-like kinds, so a
// column of ALLOW and BLOCK can be scanned at a glance.
func wordTone(word string) theme.Tone {
	switch strings.ToLower(word) {
	case "allow", "accept":
		return theme.ToneSuccess
	case "block", "reject", "drop", "deny":
		return theme.ToneDanger
	}

	return theme.ToneText
}

// placeholder is the cell of a missing value.
func placeholder() table.Cell {
	return table.Toned(format.Placeholder, theme.ToneSubtle)
}

// cell renders a value as a table cell. names resolves identifiers of a
// referenced kind to names; nil leaves values as they are. wide shows
// identifiers that resolve to nothing in full instead of summarizing them.
func cell(value any, column resource.Column, names map[string]string, wide bool) table.Cell {
	switch typed := value.(type) {
	case nil:
		return placeholder()
	case bool:
		return table.Toned(format.Bool(typed), boolTone(typed, column.Inverted))
	case []any:
		if names != nil {
			return referenceListCell(typed, column, names, wide)
		}

		return listCell(typed)
	case string:
		return textCell(typed, names, wide)
	}

	text := Compact(value)
	if text == "" {
		return placeholder()
	}

	return table.Text(text)
}

// textCell renders a string, resolved to a name when it is a reference.
func textCell(text string, names map[string]string, wide bool) table.Cell {
	if text == "" {
		return placeholder()
	}

	if names == nil {
		return table.Toned(text, wordTone(text))
	}

	if name, known := names[text]; known {
		return table.Text(name)
	}

	// An identifier that resolves to nothing tells the reader nothing; it
	// is only shown in full where there is room for detail.
	if !wide {
		return table.Toned(unknownReference, theme.ToneSubtle)
	}

	return table.Toned(text, theme.ToneMuted)
}

// listCell renders a list comma-joined, summarizing long lists.
func listCell(items []any) table.Cell {
	if len(items) == 0 {
		return placeholder()
	}

	shown := make([]string, 0, maxListItems)
	for _, item := range items[:min(len(items), maxListItems)] {
		shown = append(shown, Compact(withoutSecrets(item)))
	}

	return table.Text(summarized(shown, len(items)-len(shown), ""))
}

// referenceListCell renders a list of references by name. Identifiers that
// resolve to nothing, such as networks another API owns, are counted rather
// than printed: "LAN, +2 other", or "3 networks" when none resolves. With
// wide they are printed in full.
func referenceListCell(items []any, column resource.Column, names map[string]string, wide bool) table.Cell {
	if len(items) == 0 {
		return placeholder()
	}

	resolved, unresolved := []string{}, []string{}

	for _, item := range items {
		identifier := Compact(item)
		if name, known := names[identifier]; known {
			resolved = append(resolved, name)
			continue
		}

		unresolved = append(unresolved, identifier)
	}

	if wide {
		return table.Text(strings.Join(append(resolved, unresolved...), ", "))
	}

	if len(resolved) == 0 {
		return table.Toned(countOf(len(unresolved), strings.ToLower(column.Header)), theme.ToneMuted)
	}

	shown := resolved[:min(len(resolved), maxListItems)]
	hidden := len(resolved) - len(shown) + len(unresolved)

	suffix := ""
	if len(unresolved) > 0 {
		suffix = " other"
	}

	return table.Text(summarized(shown, hidden, suffix))
}

// summarized joins the shown items and appends how many more there are.
func summarized(shown []string, hidden int, suffix string) string {
	joined := strings.Join(shown, ", ")
	if hidden <= 0 {
		return joined
	}

	if suffix != "" {
		return joined + ", +" + strconv.Itoa(hidden) + suffix
	}

	return joined + " +" + strconv.Itoa(hidden)
}

// countOf words a count with a plural noun, as in "3 networks" and
// "1 network".
func countOf(count int, plural string) string {
	if count == 1 {
		return "1 " + strings.TrimSuffix(plural, "s")
	}

	return strconv.Itoa(count) + " " + plural
}
