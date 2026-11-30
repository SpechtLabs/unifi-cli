// Package mocks holds the hand-written mock of dashboard.Loader.
package mocks

import (
	"context"
	"sync"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
)

var _ dashboard.Loader = (*Loader)(nil)

// Loader is a dashboard.Loader for tests. The zero value works: Load
// answers with Snapshot unless LoadFunc is set. It is safe for concurrent
// use.
type Loader struct {
	// LoadFunc overrides Load.
	LoadFunc func(ctx context.Context, site api.Site) (dashboard.Snapshot, humane.Error)

	// Snapshot is what Load answers with when LoadFunc is nil. Its site is
	// replaced by the requested one.
	Snapshot dashboard.Snapshot

	mutex sync.Mutex
	sites []api.Site
}

// NewLoader returns a mock answering with a snapshot.
func NewLoader(snapshot dashboard.Snapshot) *Loader {
	return &Loader{Snapshot: snapshot}
}

// Load records the requested site and answers with LoadFunc or Snapshot.
func (loader *Loader) Load(ctx context.Context, site api.Site) (dashboard.Snapshot, humane.Error) {
	loader.mutex.Lock()
	loader.sites = append(loader.sites, site)
	loader.mutex.Unlock()

	if loader.LoadFunc != nil {
		return loader.LoadFunc(ctx, site)
	}

	snapshot := loader.Snapshot
	snapshot.Site = site

	return snapshot, nil
}

// Calls returns the sites Load was called with, in order.
func (loader *Loader) Calls() []api.Site {
	loader.mutex.Lock()
	defer loader.mutex.Unlock()

	return append([]api.Site(nil), loader.sites...)
}
