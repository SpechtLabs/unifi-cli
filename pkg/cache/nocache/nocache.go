// Package nocache implements the cache.Store that remembers nothing. It is
// what `--no-cache` and UNIFI_NO_CACHE plug in: every lookup misses, so
// every command fetches what it needs.
package nocache

import (
	"context"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/cache"
)

// Store is a cache.Store without memory.
type Store struct{}

var _ cache.Store = Store{}

// New returns a Store.
func New() Store {
	return Store{}
}

// Get implements cache.Store: it always misses.
func (Store) Get(context.Context, string, string, any) bool {
	return false
}

// Set implements cache.Store: it stores nothing.
func (Store) Set(context.Context, string, string, any, time.Duration) humane.Error {
	return nil
}

// Delete implements cache.Store.
func (Store) Delete(context.Context, string, string) humane.Error {
	return nil
}

// Clear implements cache.Store.
func (Store) Clear(context.Context, ...string) humane.Error {
	return nil
}

// Location implements cache.Store.
func (Store) Location() string {
	return ""
}
