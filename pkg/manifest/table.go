package manifest

import (
	"context"
	"slices"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// SummariesSuffice reports whether the list endpoint's summaries of a kind
// hold everything its default table shows: every column that is not wide,
// and any further field paths the caller needs, such as the one it sorts
// by. A field counts as held when at least one summary has it, in its spec
// or its status: objects only carry the fields that are set on them. Kinds
// of the internal APIs list full objects, so their summaries always
// suffice, and so does an empty list.
func SummariesSuffice(descriptor resource.Descriptor, summaries []api.Manifest, paths ...string) bool {
	if descriptor.Family != resource.FamilyIntegration || len(summaries) == 0 {
		return true
	}

	held := func(path string) bool { return anyHolds(summaries, path) }

	for _, column := range descriptor.Columns {
		if column.Wide {
			continue
		}

		if !held(column.Path) && !slices.ContainsFunc(column.Alternates, held) {
			return false
		}

		if column.Join != "" && !held(column.Join) {
			return false
		}
	}

	return !slices.ContainsFunc(paths, func(path string) bool { return path != "" && !held(path) })
}

// anyHolds reports whether at least one object has a value at a path of its
// spec or its status.
func anyHolds(documents []api.Manifest, path string) bool {
	return slices.ContainsFunc(documents, func(document api.Manifest) bool {
		if value, present := Lookup(document.Spec, path); present && value != nil {
			return true
		}

		value, present := Lookup(document.Status, path)

		return present && value != nil
	})
}

// ListForTable lists the objects of a kind for its table at the lowest
// cost: the summaries of one list call when they hold what the table shows,
// the full objects (one more request per object for kinds of the official
// API) when they do not or when wide asks for every column. paths names
// further fields the caller needs, as for SummariesSuffice. The result must
// not be sent back to the controller: it may be summaries.
func ListForTable(ctx context.Context, client unifi.Client, site api.Site, descriptor resource.Descriptor, wide bool, paths ...string) ([]api.Manifest, humane.Error) {
	if wide {
		return client.ListResources(ctx, site, descriptor)
	}

	summaries, listErr := client.ListResourceSummaries(ctx, site, descriptor)
	if listErr != nil {
		return nil, listErr
	}

	if SummariesSuffice(descriptor, summaries, paths...) {
		return summaries, nil
	}

	return client.ListResources(ctx, site, descriptor)
}
