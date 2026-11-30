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
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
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
	clock    func() time.Time
	deliver  func(dashboard.Snapshot)
}

// settle records the outcome of a part's fetch: its failure, or its result
// through store. A nil result of a failed fetch is never stored. While
// other parts are still pending, the snapshot so far is delivered.
func (collector *collector) settle(part dashboard.Part, err humane.Error, store func(snapshot *dashboard.Snapshot)) {
	collector.mutex.Lock()
	defer collector.mutex.Unlock()

	delete(collector.snapshot.Pending, part)

	if err == nil {
		store(&collector.snapshot)
	} else {
		if collector.snapshot.Errors == nil {
			collector.snapshot.Errors = map[dashboard.Part]string{}
		}

		if collector.snapshot.Failures == nil {
			collector.snapshot.Failures = map[dashboard.Part]humane.Error{}
		}

		collector.snapshot.Errors[part] = err.Error()
		collector.snapshot.Failures[part] = err
		collector.snapshot.Throttled = collector.snapshot.Throttled || transport.IsStatus(err, http.StatusTooManyRequests)
	}

	if collector.deliver == nil || len(collector.snapshot.Pending) == 0 {
		return
	}

	partial := collector.snapshot
	partial.FetchedAt = collector.clock()
	partial.Pending = maps.Clone(collector.snapshot.Pending)
	partial.Errors = maps.Clone(collector.snapshot.Errors)
	partial.Failures = maps.Clone(collector.snapshot.Failures)

	collector.deliver(partial.Indexed())
}

// Load fetches a snapshot of a site. Every part is fetched concurrently and
// bounded by the loader's timeout.
func (loader *Loader) Load(ctx context.Context, site api.Site) (dashboard.Snapshot, humane.Error) {
	return loader.Stream(ctx, site, nil)
}

// Stream fetches a snapshot of a site like Load, delivering the snapshot so
// far each time a part arrives or fails. A nil deliver makes it Load.
func (loader *Loader) Stream(ctx context.Context, site api.Site, deliver func(dashboard.Snapshot)) (dashboard.Snapshot, humane.Error) {
	if loader.client == nil {
		return dashboard.Snapshot{}, humane.New("The dashboard has no controller to load from.",
			"Select a context with `unifi ctx use <name>` or sign in with `unifi login`.")
	}

	ctx, cancel := context.WithTimeout(ctx, loader.options.timeout)
	defer cancel()

	fetches := loader.fetches(site)

	gathered := &collector{
		clock:   loader.options.clock,
		deliver: deliver,
		snapshot: dashboard.Snapshot{
			Context: loader.options.contextName,
			Site:    site,
			Cloud:   loader.options.siteManager != nil,
			Devices: []api.Device{},
			Clients: []api.Client{},
			Events:  []api.Event{},
			Pending: map[dashboard.Part]bool{},
		},
	}

	for part := range fetches {
		gathered.snapshot.Pending[part] = true
	}

	var group sync.WaitGroup

	for _, fetchPart := range fetches {
		group.Go(func() { fetchPart(ctx, gathered) })
	}

	group.Wait()

	snapshot := gathered.snapshot.Indexed()
	snapshot.FetchedAt = loader.options.clock()
	snapshot.Pending = nil

	if len(snapshot.Errors) > 0 && len(snapshot.Errors) == len(fetches) {
		return snapshot, humane.New(
			fmt.Sprintf("Nothing could be loaded from the site %q: %s", site.Name, firstFailure(snapshot)),
			"Check that the controller is reachable and the API key is valid with `unifi ctx describe`.",
			"Run `unifi sites get` to test the connection.")
	}

	return snapshot, nil
}

// firstFailure returns the text of the first failed part in the order of
// dashboard.AllParts, so the message of a failed load is stable.
func firstFailure(snapshot dashboard.Snapshot) string {
	for _, part := range dashboard.AllParts() {
		if reason := snapshot.Failed(part); reason != "" {
			return reason
		}
	}

	return ""
}

// fetch is the fetch of one part: it stores its result in the collector or
// notes its failure there.
type fetch func(ctx context.Context, gathered *collector)

// fetches returns the fetch of every part.
func (loader *Loader) fetches(site api.Site) map[dashboard.Part]fetch {
	fetches := map[dashboard.Part]fetch{
		dashboard.PartInfo: func(ctx context.Context, gathered *collector) {
			info, err := loader.client.Info(ctx)
			gathered.settle(dashboard.PartInfo, err, func(snapshot *dashboard.Snapshot) { snapshot.Controller = info })
		},
		dashboard.PartStats: func(ctx context.Context, gathered *collector) {
			stats, err := loader.client.Stats(ctx, site)
			gathered.settle(dashboard.PartStats, err, func(snapshot *dashboard.Snapshot) { snapshot.Stats = stats })
		},
		dashboard.PartDevices: func(ctx context.Context, gathered *collector) {
			devices, err := loader.client.Devices(ctx, site)
			gathered.settle(dashboard.PartDevices, err, func(snapshot *dashboard.Snapshot) { snapshot.Devices = devices })
		},
		dashboard.PartClients: func(ctx context.Context, gathered *collector) {
			clients, err := loader.client.Clients(ctx, site)
			gathered.settle(dashboard.PartClients, err, func(snapshot *dashboard.Snapshot) { snapshot.Clients = clients })
		},
		dashboard.PartEvents: func(ctx context.Context, gathered *collector) {
			events, err := loader.client.Events(ctx, site, api.EventQuery{Limit: EventLimit})
			gathered.settle(dashboard.PartEvents, err, func(snapshot *dashboard.Snapshot) { snapshot.Events = events })
		},
	}

	if loader.options.siteManager != nil {
		fetches[dashboard.PartISP] = func(ctx context.Context, gathered *collector) {
			metrics, err := loader.ispMetrics(ctx, site)
			gathered.settle(dashboard.PartISP, err, func(snapshot *dashboard.Snapshot) { snapshot.ISP = metrics })
		}
	}

	if len(loader.options.parts) == 0 {
		return fetches
	}

	for part := range fetches {
		if !slices.Contains(loader.options.parts, part) {
			delete(fetches, part)
		}
	}

	return fetches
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
