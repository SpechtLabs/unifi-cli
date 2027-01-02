package buckle

import (
	"context"
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// lookup lists the objects of a site, each kind once, for one plan or one
// step. A repository can't know the IDs of objects that Buckle creates, so a
// manifest may name the object a field refers to instead: `networkId: IoT`.
type lookup struct {
	connection connection
	registry   resource.Registry
	listed     map[api.Kind][]api.Manifest
}

// newLookup returns a lookup that has listed nothing yet.
func newLookup(connection connection, registry resource.Registry) *lookup {
	return &lookup{connection: connection, registry: registry, listed: map[api.Kind][]api.Manifest{}}
}

// summaries lists the objects of a kind, with the fields its list has.
func (lookup *lookup) summaries(ctx context.Context, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	if listed, known := lookup.listed[descriptor.Kind]; known {
		return listed, nil
	}

	listed, listErr := lookup.connection.client.ListResourceSummaries(ctx, lookup.connection.site, descriptor)
	if listErr != nil {
		return nil, listErr
	}

	lookup.listed[descriptor.Kind] = listed

	return listed, nil
}

// referenced lists the objects of a kind that fields refer to. It reports
// false for a kind that can't be listed: its references stay as they are.
func (lookup *lookup) referenced(ctx context.Context, kind api.Kind) ([]api.Manifest, bool) {
	descriptor, known := lookup.registry.Reference(kind)
	if !known {
		return nil, false
	}

	listed, listErr := lookup.summaries(ctx, descriptor)
	if listErr != nil {
		return nil, false
	}

	return listed, true
}

// resolve returns a copy of spec in which each reference that names an
// object of the site holds its ID, and the references that name none: the
// objects they name may be made by an earlier step.
func (lookup *lookup) resolve(ctx context.Context, spec map[string]any) (map[string]any, []string) {
	pending := []string{}
	resolved := lookup.walk(spec, "", func(kind api.Kind, value string) string {
		objects, listed := lookup.referenced(ctx, kind)
		if !listed || slices.ContainsFunc(objects, func(candidate api.Manifest) bool { return candidate.Metadata.ID == value }) {
			return value
		}

		for _, candidate := range objects {
			if sameName(candidate.Metadata.Name, value) {
				return candidate.Metadata.ID
			}
		}

		pending = append(pending, value)

		return value
	})

	spec, _ = resolved.(map[string]any)

	return spec, pending
}

// names returns a copy of spec in which each reference to an object of the
// site holds its name, for people to read.
func (lookup *lookup) names(ctx context.Context, spec map[string]any) map[string]any {
	named, _ := lookup.walk(spec, "", func(kind api.Kind, value string) string {
		objects, _ := lookup.referenced(ctx, kind)
		for _, candidate := range objects {
			if candidate.Metadata.ID == value && candidate.Metadata.Name != "" {
				return candidate.Metadata.Name
			}
		}

		return value
	}).(map[string]any)

	return named
}

// walk copies a value, and passes each reference below it through change.
// Lists are looked through: their items share the list's key.
func (lookup *lookup) walk(value any, key string, change func(api.Kind, string) string) any {
	switch typed := value.(type) {
	case map[string]any:
		copied := make(map[string]any, len(typed))
		for childKey, child := range typed {
			copied[childKey] = lookup.walk(child, childKey, change)
		}

		return copied
	case []any:
		copied := make([]any, 0, len(typed))
		for _, item := range typed {
			copied = append(copied, lookup.walk(item, key, change))
		}

		return copied
	case string:
		if kind, isReference := manifest.ReferenceKind(key); isReference && typed != "" {
			return change(kind, typed)
		}
	}

	return value
}

// resolveNow resolves a spec right before it is sent, once the steps before
// have made what it refers to, and fails for a reference to an object the
// site still lacks.
func (lookup *lookup) resolveNow(ctx context.Context, wanted object, spec map[string]any) (map[string]any, humane.Error) {
	resolved, pending := lookup.resolve(ctx, spec)
	if len(pending) == 0 {
		return resolved, nil
	}

	return nil, humane.New(
		fmt.Sprintf("%s refers to %s, which the site %q does not have.", capitalize(wanted.label()), quoted(pending), lookup.connection.site.Name),
		"Name an object of the site, or give its ID.",
		"Where another unit makes it, list that unit in this one's `needs`.")
}

// sameName compares two object names the way the controller treats them.
func sameName(left, right string) bool {
	return strings.EqualFold(strings.TrimSpace(left), strings.TrimSpace(right))
}

// quoted joins names in quotes.
func quoted(names []string) string {
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, fmt.Sprintf("%q", name))
	}

	return strings.Join(parts, " and ")
}

// capitalize starts a sentence.
func capitalize(text string) string {
	if text == "" {
		return text
	}

	return strings.ToUpper(text[:1]) + text[1:]
}
