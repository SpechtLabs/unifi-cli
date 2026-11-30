// Package backend is the shell's Backend over a connected session: one
// controller client, the list of its sites and the site commands act on.
//
//	backend.go  the Backend
//	options.go  the functional options
package backend

import (
	"context"
	"fmt"
	"strings"
	"sync"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/shell"
)

// Backend serves a shell from a controller client.
type Backend struct {
	client  unifi.Client
	options options
	current *selection
}

// selection holds the selected site. It is guarded on its own, because a
// background refresh reads the site while a command may switch it.
type selection struct {
	mutex sync.Mutex
	site  api.Site
}

// get returns the selected site.
func (current *selection) get() api.Site {
	current.mutex.Lock()
	defer current.mutex.Unlock()

	return current.site
}

// set selects a site.
func (current *selection) set(site api.Site) {
	current.mutex.Lock()
	defer current.mutex.Unlock()

	current.site = site
}

var _ shell.Backend = (*Backend)(nil)

// New returns a backend on a client, acting on a site.
func New(client unifi.Client, site api.Site, optionFunctions ...Option) *Backend {
	return &Backend{client: client, current: &selection{site: site}, options: resolveOptions(optionFunctions)}
}

// Client implements shell.Backend.
func (backend *Backend) Client() unifi.Client {
	return backend.client
}

// ContextName implements shell.Backend.
func (backend *Backend) ContextName() string {
	return backend.options.contextName
}

// Site implements shell.Backend.
func (backend *Backend) Site() api.Site {
	return backend.current.get()
}

// Registry implements shell.Backend.
func (backend *Backend) Registry() resource.Registry {
	return backend.options.registry
}

// Sites implements shell.Backend.
func (backend *Backend) Sites(ctx context.Context) ([]api.Site, humane.Error) {
	sites, listErr := backend.client.Sites(ctx)
	if listErr != nil {
		return nil, humane.Wrap(listErr, "The sites of the controller could not be listed.",
			"Check that the controller is reachable and the API key is valid.")
	}

	return sites, nil
}

// UseSite implements shell.Backend. A site is named by its name, its
// internal reference or its ID, ignoring case.
func (backend *Backend) UseSite(ctx context.Context, name string) (api.Site, humane.Error) {
	sites, listErr := backend.Sites(ctx)
	if listErr != nil {
		return api.Site{}, listErr
	}

	names := make([]string, 0, len(sites))

	for _, site := range sites {
		if strings.EqualFold(site.Name, name) || strings.EqualFold(site.InternalReference, name) || site.ID == name {
			backend.current.set(site)

			return site, nil
		}

		names = append(names, site.Name)
	}

	return api.Site{}, humane.New(fmt.Sprintf("The site %q does not exist on this controller.", name),
		fmt.Sprintf("Available sites: %s.", strings.Join(names, ", ")))
}
