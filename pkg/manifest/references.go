package manifest

import (
	"context"
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// referenceKeys maps the well-known field names that hold the identifier of
// another object to the kind they refer to, wherever they occur in a spec.
// It is an immutable table.
var referenceKeys = map[string]api.Kind{
	"zoneId":                resource.KindFirewallZone,
	"networkId":             resource.KindNetwork,
	"networkIds":            resource.KindNetwork,
	"native_networkconf_id": resource.KindNetworkConf,
	"networkconf_id":        resource.KindNetworkConf,
	"network_id":            resource.KindNetworkConf,
	"network_ids":           resource.KindNetworkConf,
	"mgmt_network_id":       resource.KindNetworkConf,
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
		if kind, isReference := referenceKeys[key]; isReference && typed != "" {
			found = append(found, reference{path: path, kind: kind, id: typed})
		}
	}

	return found
}

// referenceIndex answers whether a site has the objects manifests refer to,
// from what the plan has listed.
type referenceIndex struct {
	listing *siteListing
	site    api.Site
}

// newReferenceIndex returns the index over a site's listing.
func newReferenceIndex(listing *siteListing) *referenceIndex {
	return &referenceIndex{listing: listing, site: listing.site}
}

// heldReferences returns the identifiers the existing objects of a kind
// refer to. It is built once per kind and plan.
func heldReferences(existing []api.Manifest) map[string]bool {
	held := map[string]bool{}

	for _, object := range existing {
		for _, used := range collectReferences(object.Spec, "", "", nil) {
			held[used.id] = true
		}
	}

	return held
}

// check fails when spec refers to an object the site does not have. An
// identifier that an existing object of the same kind already holds (held)
// is accepted without looking further: the controller evidently knows it,
// even when it belongs to something the listed kinds do not cover, such as
// a WAN network in a firewall zone.
func (index *referenceIndex) check(ctx context.Context, descriptor resource.Descriptor, name string, spec map[string]any, held map[string]bool) humane.Error {
	for _, wanted := range collectReferences(spec, "", "", nil) {
		if held[wanted.id] {
			continue
		}

		identifiers, checkable := index.listing.known(ctx, wanted.kind)
		if !checkable || identifiers[wanted.id] {
			continue
		}

		referenced, _ := index.listing.registry.Reference(wanted.kind)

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
func (index *referenceIndex) checkPaths(ctx context.Context, descriptor resource.Descriptor, name string, changed map[string]any, held map[string]bool) humane.Error {
	nested := map[string]any{}

	for _, path := range sortedKeys(changed) {
		// The paths come from the spec itself, so they are well-formed.
		_ = Set(nested, path, changed[path])
	}

	return index.check(ctx, descriptor, name, nested, held)
}
