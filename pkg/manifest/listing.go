package manifest

import (
	"context"
	"sync"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// listWorkers bounds how many kinds are listed at once. Listing a kind of
// the official API already fans out into one request per object, so a small
// number keeps the load on the controller polite.
const listWorkers = 4

// listed is the outcome of listing one kind.
type listed struct {
	manifests []api.Manifest
	err       humane.Error
}

// listKinds lists the full objects of several kinds, a few at a time, and
// returns the outcomes in the order of the descriptors, so that what is
// built from them does not depend on which request answered first.
func listKinds(ctx context.Context, client unifi.Client, site api.Site, descriptors []resource.Descriptor) []listed {
	lister := &kindLister{
		client: client, site: site,
		outcomes: make([]listed, len(descriptors)),
		slots:    make(chan struct{}, listWorkers),
	}

	var group sync.WaitGroup

	for index, descriptor := range descriptors {
		group.Go(func() { lister.list(ctx, index, descriptor) })
	}

	group.Wait()

	return lister.outcomes
}

// kindLister lists kinds concurrently into one slot per kind.
type kindLister struct {
	client unifi.Client
	site   api.Site
	slots  chan struct{}

	mutex    sync.Mutex
	outcomes []listed
}

// list lists one kind once a worker slot is free, and stores the outcome.
func (lister *kindLister) list(ctx context.Context, index int, descriptor resource.Descriptor) {
	select {
	case lister.slots <- struct{}{}:
		defer func() { <-lister.slots }()
	case <-ctx.Done():
		lister.store(index, listed{err: humane.Wrap(ctx.Err(), "Listing was canceled.", "Run the command again.")})

		return
	}

	manifests, listErr := lister.client.ListResources(ctx, lister.site, descriptor)
	lister.store(index, listed{manifests: manifests, err: listErr})
}

// store records the outcome of one kind.
func (lister *kindLister) store(index int, outcome listed) {
	lister.mutex.Lock()
	defer lister.mutex.Unlock()

	lister.outcomes[index] = outcome
}

// siteListing holds what one plan has listed from a site, so that planning,
// type checks and reference checks never list the same kind twice.
type siteListing struct {
	client   unifi.Client
	site     api.Site
	registry resource.Registry

	objects     map[api.Kind]listed
	identifiers map[api.Kind]map[string]bool
}

// newSiteListing lists the given kinds of a site, a few at a time.
func newSiteListing(ctx context.Context, client unifi.Client, site api.Site, registry resource.Registry, descriptors []resource.Descriptor) *siteListing {
	listing := &siteListing{
		client: client, site: site, registry: registry,
		objects:     make(map[api.Kind]listed, len(descriptors)),
		identifiers: map[api.Kind]map[string]bool{},
	}

	for index, outcome := range listKinds(ctx, client, site, descriptors) {
		listing.objects[descriptors[index].Kind] = outcome
	}

	return listing
}

// existing returns the full objects of a kind that was listed up front.
func (listing *siteListing) existing(kind api.Kind) ([]api.Manifest, humane.Error) {
	outcome := listing.objects[kind]

	return outcome.manifests, outcome.err
}

// known returns the identifiers of a kind's objects on the site, and whether
// they could be determined. A kind the plan listed anyway is answered from
// that listing; any other is listed once, as summaries, which is all an
// identifier check needs. A kind that cannot be listed is not checked: a
// missing API must not block an apply.
func (listing *siteListing) known(ctx context.Context, kind api.Kind) (map[string]bool, bool) {
	if identifiers, asked := listing.identifiers[kind]; asked {
		return identifiers, identifiers != nil
	}

	listing.identifiers[kind] = nil

	objects, listable := listing.summaries(ctx, kind)
	if !listable {
		return nil, false
	}

	identifiers := make(map[string]bool, len(objects))
	for _, object := range objects {
		identifiers[object.Metadata.ID] = true
	}

	listing.identifiers[kind] = identifiers

	return identifiers, true
}

// summaries returns the objects of a referenced kind, and whether they
// could be listed.
func (listing *siteListing) summaries(ctx context.Context, kind api.Kind) ([]api.Manifest, bool) {
	if outcome, done := listing.objects[kind]; done {
		return outcome.manifests, outcome.err == nil
	}

	descriptor, registered := listing.registry.Reference(kind)
	if !registered {
		return nil, false
	}

	objects, listErr := listing.client.ListResourceSummaries(ctx, listing.site, descriptor)

	return objects, listErr == nil
}
