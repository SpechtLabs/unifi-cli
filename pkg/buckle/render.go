package buckle

import (
	"context"
	"reflect"
	"sort"

	sdk "github.com/SierraSoftworks/buckle/sdk/go"
	"go.yaml.in/yaml/v4"

	"github.com/spechtlabs/unifi-cli/pkg/manifest"
)

// diff is the text of a step that changes an object from before to after,
// for people to approve. Before is what the controller has: its secrets are
// left out, since only the values that Buckle gave are masked by the server.
// After shows a secret only where it changes, as Buckle gave it. References
// read as the names of what they point to.
func (lookup *lookup) diff(ctx context.Context, before, after map[string]any) string {
	shownBefore, shownAfter := redactPair(manifest.Normalize(before), manifest.Normalize(after), "", "")

	return sdk.Diff(lookup.text(ctx, shownBefore), lookup.text(ctx, shownAfter))
}

// text is a spec as YAML with its keys in order, or nothing for none or an
// empty one, so that a create's diff has no line for what was before.
func (lookup *lookup) text(ctx context.Context, spec any) string {
	tree, isMap := spec.(map[string]any)
	if !isMap || len(tree) == 0 {
		return ""
	}

	data, marshalErr := yaml.Marshal(lookup.names(ctx, tree))
	if marshalErr != nil {
		return ""
	}

	return string(data)
}

// redactPair walks both versions of a spec together. A secret of before is
// always redacted, and one of after where it equals before's.
func redactPair(before, after any, key, parent string) (any, any) {
	beforeMap, beforeIsMap := before.(map[string]any)
	afterMap, afterIsMap := after.(map[string]any)

	if beforeIsMap || afterIsMap {
		shownBefore, shownAfter := redactMaps(beforeMap, afterMap, key)

		return orValue(shownBefore, beforeIsMap, before), orValue(shownAfter, afterIsMap, after)
	}

	beforeList, beforeIsList := before.([]any)
	afterList, afterIsList := after.([]any)

	if beforeIsList || afterIsList {
		shownBefore, shownAfter := redactLists(beforeList, afterList, key, parent)

		return orValue(shownBefore, beforeIsList, before), orValue(shownAfter, afterIsList, after)
	}

	return redactLeaves(before, after, key, parent)
}

// redactMaps is redactPair for two objects, the fields of the one called key.
func redactMaps(before, after map[string]any, key string) (map[string]any, map[string]any) {
	shownBefore, shownAfter := map[string]any{}, map[string]any{}

	for _, childKey := range unionKeys(before, after) {
		childBefore, inBefore := before[childKey]
		childAfter, inAfter := after[childKey]
		redactedBefore, redactedAfter := redactPair(childBefore, childAfter, childKey, key)

		if inBefore {
			shownBefore[childKey] = redactedBefore
		}

		if inAfter {
			shownAfter[childKey] = redactedAfter
		}
	}

	return shownBefore, shownAfter
}

// redactLists is redactPair for two lists, item by item.
func redactLists(before, after []any, key, parent string) ([]any, []any) {
	shownBefore, shownAfter := []any{}, []any{}

	for index := range max(len(before), len(after)) {
		redactedBefore, redactedAfter := redactPair(itemAt(before, index), itemAt(after, index), key, parent)

		if index < len(before) {
			shownBefore = append(shownBefore, redactedBefore)
		}

		if index < len(after) {
			shownAfter = append(shownAfter, redactedAfter)
		}
	}

	return shownBefore, shownAfter
}

// redactLeaves is redactPair for two plain values.
func redactLeaves(before, after any, key, parent string) (any, any) {
	if !isSecretText(before, key, parent) && !isSecretText(after, key, parent) {
		return before, after
	}

	if reflect.DeepEqual(before, after) {
		return redact(before), redact(after)
	}

	return redact(before), after
}

// itemAt is the item of a list at index, or nil past its end.
func itemAt(list []any, index int) any {
	if index < len(list) {
		return list[index]
	}

	return nil
}

// isSecretText reports whether a value is a secret's text.
func isSecretText(value any, key, parent string) bool {
	text, isText := value.(string)

	return isText && text != "" && manifest.IsSecretKey(key, parent)
}

// redact stands in for a secret's text.
func redact(value any) any {
	if text, isText := value.(string); isText && text != "" {
		return manifest.Redacted
	}

	return value
}

// orValue returns shown where the value is of its shape, and the value
// itself where it is not.
func orValue(shown any, isShape bool, value any) any {
	if isShape {
		return shown
	}

	return value
}

// unionKeys returns the keys of both maps in order.
func unionKeys(left, right map[string]any) []string {
	keys := make([]string, 0, len(left)+len(right))
	for key := range left {
		keys = append(keys, key)
	}

	for key := range right {
		if _, present := left[key]; !present {
			keys = append(keys, key)
		}
	}

	sort.Strings(keys)

	return keys
}
