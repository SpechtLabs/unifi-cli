// Package mocks holds the hand-written mocks of the shell's interfaces.
//
//	backend.go   the mock Backend
//	renderer.go  the mock Renderer
package mocks

import (
	"context"
	"fmt"
	"strings"
	"sync"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	unifimocks "github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/shell"
)

// Backend is a mock of shell.Backend. NewBackend returns one on the mock
// controller client with its default data set. Like the shell itself it is
// meant for one goroutine at a time.
type Backend struct {
	// Controller is the mock client Client returns. Tests inspect its
	// recorded calls and override its methods.
	Controller *unifimocks.Client

	// Context is what ContextName returns.
	Context string

	// Current is the site Site returns. UseSite updates it.
	Current api.Site

	// Kinds is what Registry returns.
	Kinds resource.Registry

	// SitesFunc overrides Sites.
	SitesFunc func(ctx context.Context) ([]api.Site, humane.Error)

	// UseSiteFunc overrides UseSite.
	UseSiteFunc func(ctx context.Context, name string) (api.Site, humane.Error)

	uses *callLog
}

// callLog records the names UseSite was called with. It is guarded on its
// own, like the recorded calls of the other mocks.
type callLog struct {
	mutex sync.Mutex
	names []string
}

// add records a name.
func (log *callLog) add(name string) {
	log.mutex.Lock()
	defer log.mutex.Unlock()

	log.names = append(log.names, name)
}

// all returns the recorded names.
func (log *callLog) all() []string {
	log.mutex.Lock()
	defer log.mutex.Unlock()

	return append([]string{}, log.names...)
}

var _ shell.Backend = (*Backend)(nil)

// NewBackend returns a backend named "home" on the mock client's default
// data set, with a second site "Lake House" to switch to.
func NewBackend() *Backend {
	controller := unifimocks.NewClient()
	controller.SitesResult = append(controller.SitesResult,
		api.Site{ID: "5173e000-0000-4000-8000-000000000002", Name: "Lake House", InternalReference: "lake"})

	return &Backend{
		Controller: controller,
		Context:    "home",
		Current:    unifimocks.DefaultSite(),
		Kinds:      resource.Builtin(),
		uses:       &callLog{},
	}
}

// UseSiteCalls returns the names UseSite was called with.
func (backend *Backend) UseSiteCalls() []string {
	if backend.uses == nil {
		return nil
	}

	return backend.uses.all()
}

// Client implements shell.Backend.
func (backend *Backend) Client() unifi.Client {
	return backend.Controller
}

// ContextName implements shell.Backend.
func (backend *Backend) ContextName() string {
	return backend.Context
}

// Site implements shell.Backend.
func (backend *Backend) Site() api.Site {
	return backend.Current
}

// Registry implements shell.Backend.
func (backend *Backend) Registry() resource.Registry {
	return backend.Kinds
}

// Sites implements shell.Backend.
func (backend *Backend) Sites(ctx context.Context) ([]api.Site, humane.Error) {
	if backend.SitesFunc != nil {
		return backend.SitesFunc(ctx)
	}

	return backend.Controller.Sites(ctx)
}

// UseSite implements shell.Backend.
func (backend *Backend) UseSite(ctx context.Context, name string) (api.Site, humane.Error) {
	if backend.uses != nil {
		backend.uses.add(name)
	}

	if backend.UseSiteFunc != nil {
		return backend.UseSiteFunc(ctx, name)
	}

	sites, listErr := backend.Sites(ctx)
	if listErr != nil {
		return api.Site{}, listErr
	}

	for _, site := range sites {
		if strings.EqualFold(site.Name, name) || strings.EqualFold(site.InternalReference, name) {
			backend.Current = site

			return site, nil
		}
	}

	return api.Site{}, humane.New(fmt.Sprintf("The site %q does not exist on this controller.", name),
		"List the sites with `show sites`.")
}
