// Package unifisites wraps a unifi.Client for callers that took the site
// they act on from a cache.
//
// A cached site can be stale: the site may have been deleted and created
// again, which gives it a new identifier, and every call with the old one
// then answers "not found". The wrapper notices that, asks the controller
// for its sites once, and when the site of that name has another identifier
// now it repeats the call with the fresh site. The caller never learns that
// its site was stale. A "not found" that is about something else, such as a
// client that no longer exists, comes back unchanged.
package unifisites

import (
	"context"
	"strings"
	"sync"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// Refresh fetches the controller's current sites. The wiring makes it also
// replace the cached list.
type Refresh func(ctx context.Context) ([]api.Site, humane.Error)

// Client is a unifi.Client that recovers from a stale site.
type Client struct {
	inner   unifi.Client
	refresh Refresh

	mu        sync.Mutex
	refreshed bool
	fresh     []api.Site
}

var _ unifi.Client = (*Client)(nil)

// New wraps inner. refresh is called at most once, on the first "not found".
func New(inner unifi.Client, refresh Refresh) *Client {
	return &Client{inner: inner, refresh: refresh}
}

// current returns the site to call the controller with: the fresh site of
// the same name once the sites were refreshed, the given one before.
func (client *Client) current(site api.Site) api.Site {
	client.mu.Lock()
	defer client.mu.Unlock()

	for _, candidate := range client.fresh {
		if sameSite(candidate, site) {
			return candidate
		}
	}

	return site
}

// sameSite reports whether two entries name the same site.
func sameSite(left, right api.Site) bool {
	return left.ID == right.ID || strings.EqualFold(left.Name, right.Name)
}

// replaced reports whether a failed call is worth repeating: the failure is
// a "not found" and the controller now knows the site under another
// identifier than the one the call used.
func (client *Client) replaced(ctx context.Context, used api.Site, failure humane.Error) bool {
	if failure == nil || !transport.IsNotFound(failure) {
		return false
	}

	client.mu.Lock()

	if !client.refreshed {
		client.refreshed = true

		// The lock is held across the refresh so that concurrent calls of a
		// dashboard wait for one refresh instead of each starting their own.
		if sites, refreshErr := client.refresh(ctx); refreshErr == nil {
			client.fresh = sites
		}
	}

	client.mu.Unlock()

	return client.current(used).ID != used.ID
}

// Info implements unifi.Client.
func (client *Client) Info(ctx context.Context) (api.Info, humane.Error) {
	return client.inner.Info(ctx)
}

// Sites implements unifi.Client.
func (client *Client) Sites(ctx context.Context) ([]api.Site, humane.Error) {
	return client.inner.Sites(ctx)
}

// Devices implements unifi.Client.
func (client *Client) Devices(ctx context.Context, site api.Site) ([]api.Device, humane.Error) {
	used := client.current(site)

	devices, failure := client.inner.Devices(ctx, used)
	if client.replaced(ctx, used, failure) {
		return client.inner.Devices(ctx, client.current(site))
	}

	return devices, failure
}

// DeviceAction implements unifi.Client.
func (client *Client) DeviceAction(ctx context.Context, site api.Site, device api.Device, action api.DeviceAction) humane.Error {
	used := client.current(site)

	failure := client.inner.DeviceAction(ctx, used, device, action)
	if client.replaced(ctx, used, failure) {
		return client.inner.DeviceAction(ctx, client.current(site), device, action)
	}

	return failure
}

// SetPort implements unifi.Client.
func (client *Client) SetPort(ctx context.Context, site api.Site, device api.Device, portIdx int, patch api.PortPatch) humane.Error {
	used := client.current(site)

	failure := client.inner.SetPort(ctx, used, device, portIdx, patch)
	if client.replaced(ctx, used, failure) {
		return client.inner.SetPort(ctx, client.current(site), device, portIdx, patch)
	}

	return failure
}

// CyclePort implements unifi.Client.
func (client *Client) CyclePort(ctx context.Context, site api.Site, device api.Device, portIdx int) humane.Error {
	used := client.current(site)

	failure := client.inner.CyclePort(ctx, used, device, portIdx)
	if client.replaced(ctx, used, failure) {
		return client.inner.CyclePort(ctx, client.current(site), device, portIdx)
	}

	return failure
}

// Clients implements unifi.Client.
func (client *Client) Clients(ctx context.Context, site api.Site) ([]api.Client, humane.Error) {
	used := client.current(site)

	clients, failure := client.inner.Clients(ctx, used)
	if client.replaced(ctx, used, failure) {
		return client.inner.Clients(ctx, client.current(site))
	}

	return clients, failure
}

// ClientAction implements unifi.Client.
func (client *Client) ClientAction(ctx context.Context, site api.Site, target api.Client, action api.ClientAction) humane.Error {
	used := client.current(site)

	failure := client.inner.ClientAction(ctx, used, target, action)
	if client.replaced(ctx, used, failure) {
		return client.inner.ClientAction(ctx, client.current(site), target, action)
	}

	return failure
}

// Events implements unifi.Client.
func (client *Client) Events(ctx context.Context, site api.Site, query api.EventQuery) ([]api.Event, humane.Error) {
	used := client.current(site)

	events, failure := client.inner.Events(ctx, used, query)
	if client.replaced(ctx, used, failure) {
		return client.inner.Events(ctx, client.current(site), query)
	}

	return events, failure
}

// Stats implements unifi.Client.
func (client *Client) Stats(ctx context.Context, site api.Site) (api.SiteStats, humane.Error) {
	used := client.current(site)

	stats, failure := client.inner.Stats(ctx, used)
	if client.replaced(ctx, used, failure) {
		return client.inner.Stats(ctx, client.current(site))
	}

	return stats, failure
}

// Admins implements unifi.Client.
func (client *Client) Admins(ctx context.Context, site api.Site) ([]api.Admin, humane.Error) {
	used := client.current(site)

	admins, failure := client.inner.Admins(ctx, used)
	if client.replaced(ctx, used, failure) {
		return client.inner.Admins(ctx, client.current(site))
	}

	return admins, failure
}

// ListResources implements unifi.Client.
func (client *Client) ListResources(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	used := client.current(site)

	manifests, failure := client.inner.ListResources(ctx, used, descriptor)
	if client.replaced(ctx, used, failure) {
		return client.inner.ListResources(ctx, client.current(site), descriptor)
	}

	return manifests, failure
}

// ListResourceSummaries implements unifi.Client.
func (client *Client) ListResourceSummaries(ctx context.Context, site api.Site, descriptor resource.Descriptor) ([]api.Manifest, humane.Error) {
	used := client.current(site)

	manifests, failure := client.inner.ListResourceSummaries(ctx, used, descriptor)
	if client.replaced(ctx, used, failure) {
		return client.inner.ListResourceSummaries(ctx, client.current(site), descriptor)
	}

	return manifests, failure
}

// GetResource implements unifi.Client.
func (client *Client) GetResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, id string) (api.Manifest, humane.Error) {
	used := client.current(site)

	manifest, failure := client.inner.GetResource(ctx, used, descriptor, id)
	if client.replaced(ctx, used, failure) {
		return client.inner.GetResource(ctx, client.current(site), descriptor, id)
	}

	return manifest, failure
}

// CreateResource implements unifi.Client.
func (client *Client) CreateResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, manifest api.Manifest) (api.Manifest, humane.Error) {
	used := client.current(site)

	created, failure := client.inner.CreateResource(ctx, used, descriptor, manifest)
	if client.replaced(ctx, used, failure) {
		return client.inner.CreateResource(ctx, client.current(site), descriptor, manifest)
	}

	return created, failure
}

// UpdateResource implements unifi.Client.
func (client *Client) UpdateResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, manifest api.Manifest) (api.Manifest, humane.Error) {
	used := client.current(site)

	updated, failure := client.inner.UpdateResource(ctx, used, descriptor, manifest)
	if client.replaced(ctx, used, failure) {
		return client.inner.UpdateResource(ctx, client.current(site), descriptor, manifest)
	}

	return updated, failure
}

// DeleteResource implements unifi.Client.
func (client *Client) DeleteResource(ctx context.Context, site api.Site, descriptor resource.Descriptor, id string) humane.Error {
	used := client.current(site)

	failure := client.inner.DeleteResource(ctx, used, descriptor, id)
	if client.replaced(ctx, used, failure) {
		return client.inner.DeleteResource(ctx, client.current(site), descriptor, id)
	}

	return failure
}
