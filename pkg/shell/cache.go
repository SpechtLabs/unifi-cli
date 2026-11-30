package shell

import (
	"context"
	"sort"
	"sync"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// defaultCacheTTL is how long cached names stay fresh.
const defaultCacheTTL = 30 * time.Second

// refreshTimeout bounds one refresh of the cache.
const refreshTimeout = 20 * time.Second

// cache holds the names completion, help and parsing resolve against, so
// that none of them waits for the network. It is refreshed in the
// background by the front end and by commands as a side effect.
type cache struct {
	mutex    sync.Mutex
	devices  []api.Device
	clients  []api.Client
	sites    []api.Site
	objects  map[api.Kind][]string
	loadedAt time.Time
	stale    bool
}

// newCache returns an empty cache that counts as stale.
func newCache() *cache {
	return &cache{objects: map[api.Kind][]string{}, stale: true}
}

// invalidate marks the cache as outdated, for example after a change.
func (store *cache) invalidate() {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.stale = true
}

// reset drops everything, for example after switching sites.
func (store *cache) reset() {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.devices = nil
	store.clients = nil
	store.objects = map[api.Kind][]string{}
	store.stale = true
}

// fresh reports whether the cache was loaded within the time to live.
func (store *cache) fresh(now time.Time, ttl time.Duration) bool {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	return !store.stale && now.Sub(store.loadedAt) < ttl
}

// loaded marks the cache as freshly loaded.
func (store *cache) loaded(now time.Time) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.loadedAt = now
	store.stale = false
}

// setDevices stores the devices.
func (store *cache) setDevices(devices []api.Device) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.devices = devices
}

// setClients stores the clients.
func (store *cache) setClients(clients []api.Client) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.clients = clients
}

// setSites stores the sites.
func (store *cache) setSites(sites []api.Site) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.sites = sites
}

// setObjects stores the names of the objects of a kind.
func (store *cache) setObjects(kind api.Kind, manifests []api.Manifest) {
	names := make([]string, 0, len(manifests))
	for _, manifest := range manifests {
		names = append(names, manifest.Metadata.Name)
	}

	sort.Strings(names)

	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.objects[kind] = names
}

// hasObjects reports whether the objects of a kind were ever listed.
func (store *cache) hasObjects(kind api.Kind) bool {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	_, known := store.objects[kind]

	return known
}

// deviceNames returns the names of the cached devices.
func (store *cache) deviceNames() []string {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	names := make([]string, 0, len(store.devices))
	for _, device := range store.devices {
		names = append(names, device.Name)
	}

	return names
}

// portNames returns the port names of the cached device a reference names.
func (store *cache) portNames(reference string) []string {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	device, findErr := query.FindDevice(store.devices, reference)
	if findErr != nil {
		return nil
	}

	names := make([]string, 0, len(device.Ports))
	for _, port := range device.Ports {
		names = append(names, port.Name)
	}

	return names
}

// clientNames returns the names of the cached clients.
func (store *cache) clientNames() []string {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	names := make([]string, 0, len(store.clients))
	for _, client := range store.clients {
		names = append(names, client.Name)
	}

	return names
}

// siteNames returns the names of the cached sites.
func (store *cache) siteNames() []string {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	names := make([]string, 0, len(store.sites))
	for _, site := range store.sites {
		names = append(names, site.Name)
	}

	return names
}

// objectNames returns the cached names of the objects of a kind.
func (store *cache) objectNames(kind api.Kind) []string {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	return append([]string{}, store.objects[kind]...)
}

// refreshedKinds lists the kinds whose names every refresh loads; other
// kinds are cached when a command first touches them.
func refreshedKinds() []api.Kind {
	return []api.Kind{resource.KindNetwork, resource.KindWifiBroadcast, resource.KindPortProfile}
}

// Stale reports whether the names behind completion are outdated. A front
// end calls Refresh in the background when they are.
func (shell *Shell) Stale() bool {
	return !shell.cache.fresh(shell.options.now(), shell.options.cacheTTL)
}

// Refresh reloads the names behind completion: devices with their ports,
// clients, sites, networks, WiFi networks and port profiles. It is safe to
// call while the shell is otherwise idle or running a command. It loads as
// much as it can and returns the first failure.
func (shell *Shell) Refresh(ctx context.Context) humane.Error {
	ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
	defer cancel()

	client := shell.backend.Client()
	site := shell.backend.Site()

	var firstErr humane.Error

	note := func(loadErr humane.Error) {
		if loadErr != nil && firstErr == nil {
			firstErr = loadErr
		}
	}

	devices, devicesErr := client.Devices(ctx, site)
	note(devicesErr)

	if devicesErr == nil {
		shell.cache.setDevices(devices)
	}

	clients, clientsErr := client.Clients(ctx, site)
	note(clientsErr)

	if clientsErr == nil {
		shell.cache.setClients(clients)
	}

	sites, sitesErr := shell.backend.Sites(ctx)
	note(sitesErr)

	if sitesErr == nil {
		shell.cache.setSites(sites)
	}

	for _, kind := range refreshedKinds() {
		note(shell.refreshKind(ctx, kind))
	}

	shell.cache.loaded(shell.options.now())

	if firstErr != nil {
		return humane.Wrap(firstErr, "The names for completion could not be refreshed completely.",
			"Completion keeps working with the names it has.",
			"Run a `show` command to see the underlying problem.")
	}

	return nil
}

// refreshKind reloads the names of the objects of one kind.
func (shell *Shell) refreshKind(ctx context.Context, kind api.Kind) humane.Error {
	descriptor, known := shell.backend.Registry().Lookup(string(kind))
	if !known {
		return nil
	}

	manifests, listErr := shell.backend.Client().ListResources(ctx, shell.backend.Site(), descriptor)
	if listErr != nil {
		return listErr
	}

	shell.cache.setObjects(kind, manifests)

	return nil
}

// cachedNames answers a lookup from the cache alone. Completion and help
// use it, so they never wait for the network.
func (shell *Shell) cachedNames(from source, args arguments) []string {
	switch from {
	case sourceDevices:
		return shell.cache.deviceNames()
	case sourcePorts:
		return shell.cache.portNames(args.get("device"))
	case sourceClients:
		return shell.cache.clientNames()
	case sourceNetworks:
		return shell.cache.objectNames(resource.KindNetwork)
	case sourceWifi:
		return shell.cache.objectNames(resource.KindWifiBroadcast)
	case sourceProfiles:
		return shell.cache.objectNames(resource.KindPortProfile)
	case sourceSites:
		return shell.cache.siteNames()
	case sourceKinds:
		return shell.backend.Registry().Kinds()
	case sourceObjects:
		if descriptor, known := shell.backend.Registry().Lookup(args.get("kind")); known {
			return shell.cache.objectNames(descriptor.Kind)
		}
	case sourcePaths:
		if top := shell.top(); top.edit != nil {
			return top.edit.paths()
		}
	case sourceNone:
	}

	return nil
}

// loadingNames returns a lookup for Execute: it refreshes an outdated cache
// first, at most once per line, so that names with blanks resolve even on
// the first line of a script.
func (shell *Shell) loadingNames(ctx context.Context) lookup {
	refreshed := false

	return func(from source, args arguments) []string {
		if from == sourceKinds || from == sourcePaths || from == sourceNone {
			return shell.cachedNames(from, args)
		}

		if !refreshed && shell.Stale() {
			// A failed refresh is not fatal here: the command itself
			// reports the problem when it talks to the controller.
			_ = shell.Refresh(ctx)
		}

		refreshed = true

		if from == sourceObjects {
			shell.loadObjects(ctx, args.get("kind"))
		}

		return shell.cachedNames(from, args)
	}
}

// loadObjects caches the names of a kind that was not listed before.
func (shell *Shell) loadObjects(ctx context.Context, kindName string) {
	descriptor, known := shell.backend.Registry().Lookup(kindName)
	if !known || shell.cache.hasObjects(descriptor.Kind) {
		return
	}

	// Names that cannot be listed only cost the convenience of unquoted
	// names with blanks.
	_ = shell.refreshKind(ctx, descriptor.Kind)
}
