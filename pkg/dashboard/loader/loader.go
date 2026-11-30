// Package loader is the real dashboard.Loader: it fetches every part of a
// snapshot concurrently from a controller client and, for cloud accounts,
// the ISP metrics from the Site Manager.
//
//	loader.go   the Loader
//	options.go  the functional options
package loader

import (
	"context"
	"fmt"
	"sync"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
)

var _ dashboard.Loader = (*Loader)(nil)

// Loader fetches snapshots from one controller.
type Loader struct {
	client  unifi.Client
	options options
}

// New returns a loader for a controller client.
func New(client unifi.Client, optionFunctions ...Option) *Loader {
	return &Loader{client: client, options: resolveOptions(optionFunctions)}
}

// collector gathers the parts as their fetches finish.
type collector struct {
	mutex    sync.Mutex
	snapshot dashboard.Snapshot
}

// settle records the outcome of a part's fetch: its failure, or its result
// through store. A nil result of a failed fetch is never stored.
func (collector *collector) settle(part dashboard.Part, err humane.Error, store func(snapshot *dashboard.Snapshot)) {
	collector.mutex.Lock()
	defer collector.mutex.Unlock()

	if err == nil {
		store(&collector.snapshot)

		return
	}

	if collector.snapshot.Errors == nil {
		collector.snapshot.Errors = map[dashboard.Part]string{}
	}

	collector.snapshot.Errors[part] = err.Error()
}

// Load fetches a snapshot of a site. Every part is fetched concurrently and
// bounded by the loader's timeout.
func (loader *Loader) Load(ctx context.Context, site api.Site) (dashboard.Snapshot, humane.Error) {
	if loader.client == nil {
		return dashboard.Snapshot{}, humane.New("The dashboard has no controller to load from.",
			"Select a context with `unifi ctx use <name>` or sign in with `unifi login`.")
	}

	ctx, cancel := context.WithTimeout(ctx, loader.options.timeout)
	defer cancel()

	gathered := &collector{snapshot: dashboard.Snapshot{
		Context: loader.options.contextName,
		Site:    site,
		Cloud:   loader.options.siteManager != nil,
		Devices: []api.Device{},
		Clients: []api.Client{},
		Events:  []api.Event{},
	}}

	var group sync.WaitGroup

	for _, part := range loader.fetches(site) {
		group.Go(func() { part(ctx, gathered) })
	}

	group.Wait()

	snapshot := gathered.snapshot
	snapshot.FetchedAt = loader.options.clock()

	if failed := controllerFailures(snapshot); failed == len(dashboard.Parts()) {
		return snapshot, humane.New(
			fmt.Sprintf("The dashboard could not load anything from the site %q: %s", site.Name, snapshot.Errors[dashboard.PartStats]),
			"Check that the controller is reachable and the API key is valid with `unifi ctx describe`.",
			"Run `unifi sites get` to test the connection.")
	}

	return snapshot, nil
}

// controllerFailures counts the controller parts that failed.
func controllerFailures(snapshot dashboard.Snapshot) int {
	failed := 0

	for _, part := range dashboard.Parts() {
		if snapshot.Failed(part) != "" {
			failed++
		}
	}

	return failed
}

// fetch is the fetch of one part: it stores its result in the collector or
// notes its failure there.
type fetch func(ctx context.Context, gathered *collector)

// fetches returns one fetch per part.
func (loader *Loader) fetches(site api.Site) []fetch {
	fetches := make([]fetch, 0, len(dashboard.Parts())+1)

	fetches = append(fetches,
		func(ctx context.Context, gathered *collector) {
			info, err := loader.client.Info(ctx)
			gathered.settle(dashboard.PartInfo, err, func(snapshot *dashboard.Snapshot) { snapshot.Controller = info })
		},
		func(ctx context.Context, gathered *collector) {
			stats, err := loader.client.Stats(ctx, site)
			gathered.settle(dashboard.PartStats, err, func(snapshot *dashboard.Snapshot) { snapshot.Stats = stats })
		},
		func(ctx context.Context, gathered *collector) {
			devices, err := loader.client.Devices(ctx, site)
			gathered.settle(dashboard.PartDevices, err, func(snapshot *dashboard.Snapshot) { snapshot.Devices = devices })
		},
		func(ctx context.Context, gathered *collector) {
			clients, err := loader.client.Clients(ctx, site)
			gathered.settle(dashboard.PartClients, err, func(snapshot *dashboard.Snapshot) { snapshot.Clients = clients })
		},
		func(ctx context.Context, gathered *collector) {
			events, err := loader.client.Events(ctx, site, api.EventQuery{Limit: loader.options.eventLimit})
			gathered.settle(dashboard.PartEvents, err, func(snapshot *dashboard.Snapshot) { snapshot.Events = events })
		},
	)

	if loader.options.siteManager == nil {
		return fetches
	}

	return append(fetches, func(ctx context.Context, gathered *collector) {
		metrics, err := loader.ispMetrics(ctx, site)
		gathered.settle(dashboard.PartISP, err, func(snapshot *dashboard.Snapshot) { snapshot.ISP = metrics })
	})
}

// ispMetrics fetches the ISP metrics and selects the console's: the entry of
// the site when the Site Manager reports one per site, else the console's
// first.
func (loader *Loader) ispMetrics(ctx context.Context, site api.Site) (*sitemanager.ISPMetrics, humane.Error) {
	all, metricsErr := loader.options.siteManager.ISPMetrics(ctx)
	if metricsErr != nil {
		return nil, humane.Wrap(metricsErr, "The ISP metrics could not be fetched from the Site Manager.",
			"Check that the Site Manager API key is valid with `unifi ctx describe`.")
	}

	var selected *sitemanager.ISPMetrics

	for index := range all {
		entry := &all[index]
		if loader.options.consoleID != "" && entry.ConsoleID != loader.options.consoleID {
			continue
		}

		if selected == nil || (site.ID != "" && entry.SiteID == site.ID) {
			selected = entry
		}
	}

	if selected == nil {
		return nil, humane.New("The Site Manager reports no ISP metrics for this console.",
			"ISP metrics need a UniFi OS console with a recent Network version.",
			"List the consoles of the account with `unifi consoles get`.")
	}

	return selected, nil
}
