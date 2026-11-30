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

// background is the line number of loads that no line asked for.
const background = 0

// cacheKey names one independently loaded part of the cache.
type cacheKey string

// The parts of the cache that are not kinds.
const (
	keyDevices cacheKey = "devices"
	keyClients cacheKey = "clients"
	keySites   cacheKey = "sites"
)

// kindKey returns the cache key of the object names of a kind.
func kindKey(kind api.Kind) cacheKey {
	return cacheKey("kind:" + string(kind))
}

// refreshedKinds lists the kinds whose names a refresh keeps fresh; other
// kinds are loaded when a line first names them.
func refreshedKinds() []api.Kind {
	return []api.Kind{resource.KindNetwork, resource.KindWifiBroadcast, resource.KindPortProfile}
}

// refreshedKeys lists the parts of the cache a refresh keeps fresh.
func refreshedKeys() []cacheKey {
	kinds := refreshedKinds()

	keys := make([]cacheKey, 0, len(kinds)+3) //nolint:mnd // the three parts that are not kinds
	keys = append(keys, keyDevices, keyClients, keySites)

	for _, kind := range kinds {
		keys = append(keys, kindKey(kind))
	}

	return keys
}

// stamp records when, and for which line, a part of the cache was loaded.
type stamp struct {
	at   time.Time
	line int
}

// cache holds the names completion, help and parsing resolve against, so
// that none of them waits for the network. Every part is loaded, aged and
// invalidated on its own. A generation counter guards against a load that
// was started for another site: its result is dropped.
type cache struct {
	mutex      sync.Mutex
	generation int
	devices    []api.Device
	clients    []api.Client
	sites      []api.Site
	objects    map[api.Kind][]string
	loaded     map[cacheKey]stamp
}

// newCache returns an empty cache in which nothing is fresh.
func newCache() *cache {
	return &cache{objects: map[api.Kind][]string{}, loaded: map[cacheKey]stamp{}}
}

// current returns the generation loads must present when they store.
func (store *cache) current() int {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	return store.generation
}

// invalidate marks parts of the cache as outdated, for example after a
// change that touched them.
func (store *cache) invalidate(keys ...cacheKey) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	for _, key := range keys {
		delete(store.loaded, key)
	}
}

// reset drops everything and starts a new generation, for example after
// switching sites. Loads that are still in flight store nothing.
func (store *cache) reset() {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.generation++
	store.devices = nil
	store.clients = nil
	store.sites = nil
	store.objects = map[api.Kind][]string{}
	store.loaded = map[cacheKey]stamp{}
}

// fresh reports whether a part was loaded within the time to live.
func (store *cache) fresh(key cacheKey, now time.Time, ttl time.Duration) bool {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	loaded, known := store.loaded[key]

	return known && now.Sub(loaded.at) < ttl
}

// accept marks a part as loaded, unless the load belongs to an older
// generation. The caller holds the mutex.
func (store *cache) accept(generation int, key cacheKey, loaded stamp) bool {
	if generation != store.generation {
		return false
	}

	store.loaded[key] = loaded

	return true
}

// setDevices stores the devices.
func (store *cache) setDevices(generation int, devices []api.Device, loaded stamp) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	if store.accept(generation, keyDevices, loaded) {
		store.devices = devices
	}
}

// setClients stores the clients.
func (store *cache) setClients(generation int, clients []api.Client, loaded stamp) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	if store.accept(generation, keyClients, loaded) {
		store.clients = clients
	}
}

// setSites stores the sites.
func (store *cache) setSites(generation int, sites []api.Site, loaded stamp) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	if store.accept(generation, keySites, loaded) {
		store.sites = sites
	}
}

// setObjects stores the names of the objects of a kind.
func (store *cache) setObjects(generation int, kind api.Kind, manifests []api.Manifest, loaded stamp) {
	names := make([]string, 0, len(manifests))
	for _, manifest := range manifests {
		names = append(names, manifest.Metadata.Name)
	}

	sort.Strings(names)

	store.mutex.Lock()
	defer store.mutex.Unlock()

	if store.accept(generation, kindKey(kind), loaded) {
		store.objects[kind] = names
	}
}

// devicesOf returns the devices when they were loaded for the given line,
// so that one line never lists them twice.
func (store *cache) devicesOf(line int) ([]api.Device, bool) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	if loaded, known := store.loaded[keyDevices]; !known || loaded.line != line {
		return nil, false
	}

	return append([]api.Device{}, store.devices...), true
}

// clientsOf returns the clients when they were loaded for the given line.
func (store *cache) clientsOf(line int) ([]api.Client, bool) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	if loaded, known := store.loaded[keyClients]; !known || loaded.line != line {
		return nil, false
	}

	return append([]api.Client{}, store.clients...), true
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

// Stale reports whether some of the names behind completion are outdated.
// A front end calls Refresh in the background when they are.
func (shell *Shell) Stale() bool {
	return len(shell.staleKeys(refreshedKeys())) > 0
}

// staleKeys returns the keys that are not fresh.
func (shell *Shell) staleKeys(keys []cacheKey) []cacheKey {
	now := shell.options.now()
	stale := make([]cacheKey, 0, len(keys))

	for _, key := range keys {
		if !shell.cache.fresh(key, now, shell.options.cacheTTL) {
			stale = append(stale, key)
		}
	}

	return stale
}

// Refresh reloads the outdated names behind completion: devices with their
// ports, clients, sites, networks, WiFi networks and port profiles. Parts
// that are still fresh cost nothing, the others are loaded side by side. It
// is safe to call while a command runs. It loads as much as it can and
// returns the first failure. Names loaded for a site the shell has left in
// the meantime are dropped.
func (shell *Shell) Refresh(ctx context.Context) humane.Error {
	if loadErr := shell.load(ctx, shell.staleKeys(refreshedKeys()), background); loadErr != nil {
		return humane.Wrap(loadErr, "The names for completion could not be refreshed completely.",
			"Completion keeps working with the names it has.",
			"Run a `show` command to see the underlying problem.")
	}

	return nil
}

// load fetches parts of the cache side by side and returns the first
// failure. line is the number of the line the load is for.
func (shell *Shell) load(ctx context.Context, keys []cacheKey, line int) humane.Error {
	if len(keys) == 0 {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
	defer cancel()

	// The generation is read before the site: a site switch in between
	// makes this load one of an older generation, and its result is dropped.
	job := &loadJob{shell: shell, generation: shell.cache.current(), site: shell.backend.Site(), line: line}

	var group sync.WaitGroup

	for _, key := range keys {
		group.Go(func() { job.run(ctx, key) })
	}

	group.Wait()

	return job.firstErr
}

// loadJob is one load of several parts of the cache side by side.
type loadJob struct {
	shell      *Shell
	generation int
	site       api.Site
	line       int

	mutex    sync.Mutex
	firstErr humane.Error
}

// run fetches one part and keeps the first failure of the job.
func (job *loadJob) run(ctx context.Context, key cacheKey) {
	loadErr := job.shell.loadKey(ctx, job.site, job.generation, key, job.line)
	if loadErr == nil {
		return
	}

	job.mutex.Lock()
	defer job.mutex.Unlock()

	if job.firstErr == nil {
		job.firstErr = loadErr
	}
}

// loadKey fetches one part of the cache and stores it.
func (shell *Shell) loadKey(ctx context.Context, site api.Site, generation int, key cacheKey, line int) humane.Error {
	loaded := stamp{at: shell.options.now(), line: line}
	client := shell.backend.Client()

	switch key {
	case keyDevices:
		devices, listErr := client.Devices(ctx, site)
		if listErr != nil {
			return listErr
		}

		// The same order as `unifi devices get`: by role, then by name.
		if sortErr := query.SortDevices(devices, "", false); sortErr != nil {
			return sortErr
		}

		shell.cache.setDevices(generation, devices, loaded)
	case keyClients:
		clients, listErr := client.Clients(ctx, site)
		if listErr != nil {
			return listErr
		}

		shell.cache.setClients(generation, clients, loaded)
	case keySites:
		sites, listErr := shell.backend.Sites(ctx)
		if listErr != nil {
			return listErr
		}

		shell.cache.setSites(generation, sites, loaded)
	default:
		return shell.loadKind(ctx, site, generation, key, loaded)
	}

	return nil
}

// loadKind fetches the names of the objects of the kind behind a key. One
// list call is enough for names, so it asks for summaries.
func (shell *Shell) loadKind(ctx context.Context, site api.Site, generation int, key cacheKey, loaded stamp) humane.Error {
	for _, descriptor := range shell.backend.Registry().All() {
		if kindKey(descriptor.Kind) != key {
			continue
		}

		manifests, listErr := shell.backend.Client().ListResourceSummaries(ctx, site, descriptor)
		if listErr != nil {
			return listErr
		}

		shell.cache.setObjects(generation, descriptor.Kind, manifests, loaded)

		return nil
	}

	return nil
}

// keyOf returns the part of the cache a source of names lives in, and
// whether it lives in the cache at all.
func (shell *Shell) keyOf(from source, args arguments) (cacheKey, bool) {
	switch from {
	case sourceDevices, sourcePorts:
		return keyDevices, true
	case sourceClients:
		return keyClients, true
	case sourceSites:
		return keySites, true
	case sourceNetworks:
		return kindKey(resource.KindNetwork), true
	case sourceWifi:
		return kindKey(resource.KindWifiBroadcast), true
	case sourceProfiles:
		return kindKey(resource.KindPortProfile), true
	case sourceObjects:
		if descriptor, known := shell.backend.Registry().Lookup(args.get("kind")); known {
			return kindKey(descriptor.Kind), true
		}
	case sourceKinds, sourcePaths, sourceNone:
	}

	return "", false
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

// loadingNames returns a lookup for Execute: before it answers, it loads
// the one part of the cache the lookup needs when that part is outdated,
// so that names with blanks resolve even on the first line of a script,
// and nothing else is fetched.
func (shell *Shell) loadingNames(ctx context.Context) lookup {
	return func(from source, args arguments) []string {
		if key, cached := shell.keyOf(from, args); cached {
			// A failed load is not fatal here: the command itself reports
			// the problem when it talks to the controller.
			_ = shell.load(ctx, shell.staleKeys([]cacheKey{key}), shell.line)
		}

		return shell.cachedNames(from, args)
	}
}
