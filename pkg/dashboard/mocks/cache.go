package mocks

import (
	"context"
	"sync"

	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
)

var _ dashboard.SnapshotCache = (*Cache)(nil)

// Cache is an in-memory dashboard.SnapshotCache for tests. The zero value
// is an empty cache. It is safe for concurrent use.
type Cache struct {
	mutex    sync.Mutex
	snapshot dashboard.Snapshot
	filled   bool
	stores   int
}

// NewCache returns a cache that already holds a snapshot.
func NewCache(snapshot dashboard.Snapshot) *Cache {
	return &Cache{snapshot: snapshot, filled: true}
}

// Load returns the stored snapshot, if any.
func (cache *Cache) Load(context.Context) (dashboard.Snapshot, bool) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()

	return cache.snapshot, cache.filled
}

// Store keeps a snapshot and counts the call.
func (cache *Cache) Store(_ context.Context, snapshot dashboard.Snapshot) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()

	cache.snapshot, cache.filled = snapshot, true
	cache.stores++
}

// Stores returns how often Store was called.
func (cache *Cache) Stores() int {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()

	return cache.stores
}
