package manifest

import (
	"context"
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// referenceKeys maps the well-known field names that hold the identifier of
// another object to the kind they refer to, wherever they occur in a spec.
func referenceKeys() map[string]api.Kind {
	return map[string]api.Kind{
		"zoneId":                resource.KindFirewallZone,
		"networkId":             resource.KindNetwork,
		"networkIds":            resource.KindNetwork,
		"native_networkconf_id": resource.KindNetworkConf,
		"networkconf_id":        resource.KindNetworkConf,
		"network_id":            resource.KindNetworkConf,
	}
}

// reference is one identifier a spec holds for another object.
type reference struct {
	path string
	kind api.Kind
	id   string
}

// collectReferences lists the references below a value. Lists are looked
// through; their items share the list's path.
func collectReferences(value any, path, key string, found []reference) []reference {
	switch typed := value.(type) {
	case map[string]any:
		for _, childKey := range sortedKeys(typed) {
			childPath := childKey
			if path != "" {
				childPath = path + "." + childKey
			}

			found = collectReferences(typed[childKey], childPath, childKey, found)
		}
	case []any:
		for _, item := range typed {
			found = collectReferences(item, path, key, found)
		}
	case string:
		if kind, isReference := referenceKeys()[key]; isReference && typed != "" {
			found = append(found, reference{path: path, kind: kind, id: typed})
		}
	}

	return found
}

// referenceIndex answers whether a site has the objects manifests refer to.
// It lists each referenced kind once, when first asked.
type referenceIndex struct {
	client   unifi.Client
	site     api.Site
	registry resource.Registry
	known    map[api.Kind]map[string]bool
}

// newReferenceIndex returns an empty index for a site.
func newReferenceIndex(client unifi.Client, site api.Site, registry resource.Registry) *referenceIndex {
	return &referenceIndex{client: client, site: site, registry: registry, known: map[api.Kind]map[string]bool{}}
}

// identifiers returns the identifiers of a kind's objects on the site, and
// whether they could be listed. A kind that cannot be listed is not checked:
// a missing API must not block an apply.
func (index *referenceIndex) identifiers(ctx context.Context, kind api.Kind) (map[string]bool, bool) {
	if identifiers, listed := index.known[kind]; listed {
		return identifiers, identifiers != nil
	}

	index.known[kind] = nil

	descriptor, known := index.registry.Reference(kind)
	if !known {
		return nil, false
	}

	objects, listErr := index.client.ListResources(ctx, index.site, descriptor)
	if listErr != nil {
		return nil, false
	}

	identifiers := make(map[string]bool, len(objects))
	for _, object := range objects {
		identifiers[object.Metadata.ID] = true
	}

	index.known[kind] = identifiers

	return identifiers, true
}

// check fails when spec refers to an object the site does not have. An
// identifier that an existing object of the same kind already holds is
// accepted without looking further: the controller evidently knows it, even
// when it belongs to something the listed kinds do not cover, such as a WAN
// network in a firewall zone.
func (index *referenceIndex) check(ctx context.Context, descriptor resource.Descriptor, name string, spec map[string]any, existing []api.Manifest) humane.Error {
	references := collectReferences(spec, "", "", nil)
	if len(references) == 0 {
		return nil
	}

	held := map[string]bool{}

	for _, object := range existing {
		for _, used := range collectReferences(object.Spec, "", "", nil) {
			held[used.id] = true
		}
	}

	for _, wanted := range references {
		if held[wanted.id] {
			continue
		}

		identifiers, listed := index.identifiers(ctx, wanted.kind)
		if !listed || identifiers[wanted.id] {
			continue
		}

		referenced, _ := index.registry.Reference(wanted.kind)

		return humane.New(
			fmt.Sprintf("The %s %q refers to the %s %q in %q, which site %q does not have.",
				descriptor.Singular, name, referenced.Singular, wanted.id, wanted.path, index.site.Name),
			"Manifests reference other objects by their controller ID, so they are not portable across sites or controllers yet.",
			fmt.Sprintf("Replace the ID in %q with one of site %q; %s", wanted.path, index.site.Name, listAdvice(referenced)),
			"Apply the manifest to the site it was exported from.")
	}

	return nil
}

// listAdvice says how to list the identifiers of a referenced kind.
func listAdvice(referenced resource.Descriptor) string {
	if referenced.Command == "" {
		return "the controller's web interface shows them."
	}

	return fmt.Sprintf("list them with `unifi %s get --output wide`.", referenced.Command)
}

// checkPaths is check for the fields of an update that change, given as a
// map from their dotted path to their new value.
func (index *referenceIndex) checkPaths(ctx context.Context, descriptor resource.Descriptor, name string, changed map[string]any, existing []api.Manifest) humane.Error {
	nested := map[string]any{}

	for _, path := range sortedKeys(changed) {
		setNested(nested, path, changed[path])
	}

	return index.check(ctx, descriptor, name, nested, existing)
}

// setNested stores a value at a dotted path of a tree, creating the objects
// on the way.
func setNested(tree map[string]any, path string, value any) {
	current := tree

	segments := strings.Split(path, ".")
	for _, segment := range segments[:len(segments)-1] {
		child, isObject := current[segment].(map[string]any)
		if !isObject {
			child = map[string]any{}
			current[segment] = child
		}

		current = child
	}

	current[segments[len(segments)-1]] = value
}
