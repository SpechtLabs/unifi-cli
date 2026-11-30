// Package cache defines unifi-cli's on-disk cache: a small store of values
// that are cheap to fetch again but slow enough to notice, such as the list
// of a controller's sites or the candidates of a shell completion.
//
// A cache NEVER holds a secret. API keys, session cookies, passphrases and
// the like belong in the credential store (pkg/credential) and nowhere else.
// The store refuses a value that carries a field named like a secret (see
// guard.go), so that a mistake fails loudly in a test instead of writing a
// key to a file. Everything in the cache can be deleted at any time: the
// only consequence is a slower next command.
//
//	interface.go  the Store interface
//	errors.go     the typed failures callers match on
//	guard.go      the check that keeps secrets out
//	disk/         the Store backed by files in the state directory
//	nocache/      the Store that remembers nothing, for --no-cache
//	mocks/        a hand-written in-memory mock for tests
package cache

import (
	"context"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// Store keeps values under a key within a namespace until they expire.
//
// A namespace groups the entries of one use ("sites", "completion") so that
// they can be cleared together. It is a short lowercase word and becomes a
// directory name. A key is any string: it identifies what the value was
// fetched for, typically a controller, an account and a site.
//
// Values are encoded as JSON, so a value read back is equal to the value
// stored as far as JSON can tell.
type Store interface {
	// Get decodes the value stored under key into the value target points
	// to and reports whether there was one. A missing, expired or unreadable
	// entry is a miss: a cache never fails a command.
	Get(ctx context.Context, namespace, key string, target any) bool

	// Set stores value under key for the given time to live. It fails with a
	// cause of SecretError when value carries a field that looks like a
	// secret. Callers usually log the failure and carry on.
	Set(ctx context.Context, namespace, key string, value any, timeToLive time.Duration) humane.Error

	// Delete removes the entry under key. A missing entry is not a failure.
	Delete(ctx context.Context, namespace, key string) humane.Error

	// Clear removes every entry of the namespaces, or the whole cache when
	// none is named.
	Clear(ctx context.Context, namespaces ...string) humane.Error

	// Location names where the cache keeps its entries, for messages. It is
	// empty for a store that keeps nothing on disk.
	Location() string
}
