// Package mocks holds the hand-written mock of cache.Store.
package mocks

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/cache"
)

// The methods a Call records.
const (
	MethodGet    = "Get"
	MethodSet    = "Set"
	MethodDelete = "Delete"
	MethodClear  = "Clear"
)

// Call is one recorded invocation of a Store method.
type Call struct {
	// Method is the invoked method.
	Method string

	// Namespace is the namespace argument; for Clear, the first one.
	Namespace string

	// Key is the key argument.
	Key string

	// Hit reports whether a Get found a value.
	Hit bool
}

// item is one stored value.
type item struct {
	value     []byte
	expiresAt time.Time
}

// Store is an in-memory cache.Store that records its calls. The zero value
// is ready to use; it applies the same guard against secrets as the real
// store and expires entries by Clock.
type Store struct {
	mu sync.Mutex

	// Clock is the time entries expire by. NewStore sets the real clock.
	Clock func() time.Time

	// SetError makes Set fail when set.
	SetError humane.Error

	items map[string]item
	calls []Call
}

var _ cache.Store = (*Store)(nil)

// NewStore returns an empty Store on the real clock.
func NewStore() *Store {
	return &Store{Clock: time.Now}
}

// now returns the store's time. A store without a clock stands still at the
// zero time, so that nothing in it ever expires.
func (store *Store) now() time.Time {
	if store.Clock != nil {
		return store.Clock()
	}

	return time.Time{}
}

// Get implements cache.Store.
func (store *Store) Get(_ context.Context, namespace, key string, target any) bool {
	store.mu.Lock()
	defer store.mu.Unlock()

	stored, found := store.items[namespace+"\x00"+key]
	hit := found && store.now().Before(stored.expiresAt) && json.Unmarshal(stored.value, target) == nil

	store.calls = append(store.calls, Call{Method: MethodGet, Namespace: namespace, Key: key, Hit: hit})

	return hit
}

// Set implements cache.Store.
func (store *Store) Set(_ context.Context, namespace, key string, value any, timeToLive time.Duration) humane.Error {
	store.mu.Lock()
	defer store.mu.Unlock()

	store.calls = append(store.calls, Call{Method: MethodSet, Namespace: namespace, Key: key})

	if store.SetError != nil {
		return store.SetError
	}

	encoded, guardErr := cache.Guard(value, nil)
	if guardErr != nil {
		return guardErr
	}

	if store.items == nil {
		store.items = map[string]item{}
	}

	store.items[namespace+"\x00"+key] = item{value: encoded, expiresAt: store.now().Add(timeToLive)}

	return nil
}

// Delete implements cache.Store.
func (store *Store) Delete(_ context.Context, namespace, key string) humane.Error {
	store.mu.Lock()
	defer store.mu.Unlock()

	store.calls = append(store.calls, Call{Method: MethodDelete, Namespace: namespace, Key: key})
	delete(store.items, namespace+"\x00"+key)

	return nil
}

// Clear implements cache.Store.
func (store *Store) Clear(_ context.Context, namespaces ...string) humane.Error {
	store.mu.Lock()
	defer store.mu.Unlock()

	if len(namespaces) == 0 {
		store.calls = append(store.calls, Call{Method: MethodClear})
		store.items = nil

		return nil
	}

	for _, namespace := range namespaces {
		store.calls = append(store.calls, Call{Method: MethodClear, Namespace: namespace})

		for name := range store.items {
			if len(name) > len(namespace) && name[:len(namespace)+1] == namespace+"\x00" {
				delete(store.items, name)
			}
		}
	}

	return nil
}

// Location implements cache.Store.
func (store *Store) Location() string {
	return "memory"
}

// Calls returns a copy of the recorded invocations in call order.
func (store *Store) Calls() []Call {
	store.mu.Lock()
	defer store.mu.Unlock()

	return append([]Call(nil), store.calls...)
}

// Len returns how many entries are stored, expired ones included.
func (store *Store) Len() int {
	store.mu.Lock()
	defer store.mu.Unlock()

	return len(store.items)
}
