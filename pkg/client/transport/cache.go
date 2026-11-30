package transport

import (
	"context"
	"errors"
	"sync"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

const (
	// maxCacheEntries bounds how many responses a client remembers.
	maxCacheEntries = 256

	// maxCachedBytes is the largest response body worth remembering.
	maxCachedBytes = 4 << 20
)

// responseCache makes identical reads cheap. Reads that are issued while an
// identical one is in flight share its response, and a completed response is
// reused until it is older than the time to live. Errors are never
// remembered, and any write forgets everything.
type responseCache struct {
	mutex      sync.Mutex
	ttl        time.Duration
	clock      func() time.Time
	entries    map[string]cacheEntry
	flights    map[string]*flight
	generation uint64
}

type cacheEntry struct {
	body    []byte
	expires time.Time
}

// flight is a read in progress that later identical reads wait for.
type flight struct {
	done chan struct{}
	body []byte
	err  humane.Error
}

func newResponseCache(ttl time.Duration, clock func() time.Time) *responseCache {
	return &responseCache{ttl: ttl, clock: clock, entries: map[string]cacheEntry{}, flights: map[string]*flight{}}
}

// fetch returns the response for key: from memory, from an identical read in
// flight, or by calling load.
func (cache *responseCache) fetch(ctx context.Context, key string, load func() ([]byte, humane.Error)) ([]byte, humane.Error) {
	body, running, leader := cache.join(key)

	switch {
	case body != nil:
		return body, nil
	case running != nil:
		return cache.follow(ctx, running, load)
	}

	body, err := load()
	cache.land(key, leader, body, err)

	return body, err
}

// join looks key up. It returns the remembered body, or the flight to wait
// for, or registers the caller as the leader of a new flight.
func (cache *responseCache) join(key string) ([]byte, *flight, *leadership) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()

	if entry, found := cache.entries[key]; found && cache.clock().Before(entry.expires) {
		return entry.body, nil, nil
	}

	if running, found := cache.flights[key]; found {
		return nil, running, nil
	}

	started := &flight{done: make(chan struct{})}
	cache.flights[key] = started

	return nil, nil, &leadership{flight: started, generation: cache.generation}
}

// leadership is what the caller that performs a read holds until it lands.
type leadership struct {
	flight     *flight
	generation uint64
}

// follow waits for an identical read and shares its outcome. When the
// caller's context ends first, it reports its own cancellation.
func (cache *responseCache) follow(ctx context.Context, running *flight, load func() ([]byte, humane.Error)) ([]byte, humane.Error) {
	select {
	case <-running.done:
	case <-ctx.Done():
		return load()
	}

	// A failure is shared like a success: when the server is down or rate
	// limiting, every waiting caller repeating the request on its own would
	// only make it worse. The exception is a leader that gave up because its
	// own context ended, which says nothing about the server.
	if running.err != nil {
		if errors.Is(running.err, context.Canceled) || errors.Is(running.err, context.DeadlineExceeded) {
			return load()
		}

		return nil, running.err
	}

	return running.body, nil
}

// land completes a flight and remembers its response, unless it failed or a
// write happened while it was in the air.
func (cache *responseCache) land(key string, leader *leadership, body []byte, err humane.Error) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()

	delete(cache.flights, key)

	if err == nil && leader.generation == cache.generation && len(body) <= maxCachedBytes {
		cache.makeRoom()
		cache.entries[key] = cacheEntry{body: body, expires: cache.clock().Add(cache.ttl)}
	}

	leader.flight.body, leader.flight.err = body, err
	close(leader.flight.done)
}

// makeRoom drops expired entries and, when the cache is still full, the
// entry closest to expiry. The caller holds the lock.
func (cache *responseCache) makeRoom() {
	now := cache.clock()
	oldest := ""

	for key, entry := range cache.entries {
		if !now.Before(entry.expires) {
			delete(cache.entries, key)

			continue
		}

		if oldest == "" || entry.expires.Before(cache.entries[oldest].expires) {
			oldest = key
		}
	}

	if len(cache.entries) >= maxCacheEntries {
		delete(cache.entries, oldest)
	}
}

// invalidate forgets every response, and keeps reads that are in flight
// from being remembered when they land.
func (cache *responseCache) invalidate() {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()

	cache.generation++
	cache.entries = map[string]cacheEntry{}
}
