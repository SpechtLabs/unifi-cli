package manifest

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// ExportOptions tunes an export.
type ExportOptions struct {
	// Kinds limits the export to these kinds (by kind, plural or singular).
	// Empty exports every kind.
	Kinds []string

	// KeepIDs keeps metadata.id in the manifests. IDs are dropped by
	// default so manifests read cleanly and stay stable in version control.
	KeepIDs bool

	// IncludeSystem keeps the objects the system defines and does not let
	// anyone change. They are left out by default: they are not the user's
	// configuration.
	IncludeSystem bool

	// ShowSecrets keeps secrets such as passphrases and keys in the
	// manifests. By default they are replaced by Redacted, which apply
	// reads as "keep the value the controller has".
	ShowSecrets bool

	// SkipUnavailable skips kinds the controller cannot list (for example
	// because it is too old) instead of failing the export. The skipped
	// kinds are reported.
	SkipUnavailable bool
}

// Export dumps a site's configuration as manifests, ordered by kind (in
// catalog order) and then by name. It returns the kinds it skipped.
func Export(ctx context.Context, client unifi.Client, site api.Site, registry resource.Registry, options ExportOptions) ([]api.Manifest, []resource.Descriptor, humane.Error) {
	descriptors, selectErr := selectKinds(registry, options.Kinds)
	if selectErr != nil {
		return nil, nil, selectErr
	}

	exported := []api.Manifest{}
	skipped := []resource.Descriptor{}

	// The kinds are listed a few at a time; the manifests are assembled in
	// catalog order whichever answers first.
	outcomes := listKinds(ctx, client, site, descriptors)

	for index, descriptor := range descriptors {
		manifests, listErr := outcomes[index].manifests, outcomes[index].err
		if listErr != nil {
			if options.SkipUnavailable {
				skipped = append(skipped, descriptor)
				continue
			}

			return nil, nil, humane.Wrap(listErr, fmt.Sprintf("The %s could not be exported.", descriptor.HumanPlural()),
				"Export only the kinds your controller supports by naming them, for example `unifi export networks wifi-broadcasts`.",
				"Pass `--skip-unavailable` to leave out kinds the controller cannot list.")
		}

		exported = append(exported, exportKind(descriptor, manifests, options)...)
	}

	return exported, skipped, nil
}

// exportKind turns the objects of one kind into manifests for export.
func exportKind(descriptor resource.Descriptor, manifests []api.Manifest, options ExportOptions) []api.Manifest {
	// The slice belongs to the client, which may hand the same listing to
	// the next caller: filter and sort a copy.
	manifests = slices.Clone(manifests)

	if !options.IncludeSystem {
		manifests = slices.DeleteFunc(manifests, IsSystem)
	}

	slices.SortStableFunc(manifests, func(left, right api.Manifest) int {
		return cmp.Or(
			strings.Compare(strings.ToLower(left.Metadata.Name), strings.ToLower(right.Metadata.Name)),
			strings.Compare(Identity(descriptor, left), Identity(descriptor, right)),
			strings.Compare(left.Metadata.ID, right.Metadata.ID),
		)
	})

	ambiguous := Ambiguous(descriptor, manifests)
	exported := make([]api.Manifest, 0, len(manifests))

	for index, manifest := range manifests {
		// Objects that cannot be told apart by name and key fields keep
		// their ID, or the export could not be applied again.
		if !options.KeepIDs && !ambiguous[index] {
			manifest.Metadata.ID = ""
		}

		// The status is the controller's business; a manifest under
		// version control states only what the user wants.
		manifest.Status = nil

		spec := normalizeMap(manifest.Spec)
		if !options.ShowSecrets {
			spec = Redact(spec)
		}

		// The name lives in metadata; repeating it in the spec would
		// invite the two to drift apart.
		if descriptor.NameField != "" {
			delete(spec, descriptor.NameField)
		}

		manifest.Spec = spec
		exported = append(exported, manifest)
	}

	return exported
}

// selectKinds resolves kind names against the registry, keeping catalog
// order.
func selectKinds(registry resource.Registry, names []string) ([]resource.Descriptor, humane.Error) {
	if len(names) == 0 {
		// Ephemeral kinds, such as vouchers, are not configuration: they
		// are exported only when asked for by name.
		return slices.DeleteFunc(registry.All(), func(descriptor resource.Descriptor) bool { return descriptor.Ephemeral }), nil
	}

	wanted := map[api.Kind]bool{}

	for _, name := range names {
		descriptor, known := registry.Lookup(name)
		if !known {
			return nil, humane.New(fmt.Sprintf("%q is not a known kind.", name),
				fmt.Sprintf("Use one of: %s.", strings.Join(registry.Names(), ", ")),
				"A kind is also accepted by its manifest kind, such as WifiBroadcast; `unifi resources get` lists both.")
		}

		wanted[descriptor.Kind] = true
	}

	selected := []resource.Descriptor{}

	for _, descriptor := range registry.All() {
		if wanted[descriptor.Kind] {
			selected = append(selected, descriptor)
		}
	}

	return selected, nil
}
