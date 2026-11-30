// Package disk implements cache.Store with one file per entry below a
// directory, normally ~/.local/state/unifi-cli/cache.
//
//	<directory>/<namespace>/<hash of the key>.json
//
// The directory is only readable by its owner (0700, files 0600). Entries
// are written to a temporary file and renamed into place, so that several
// unifi processes, such as two shells completing at once, never see a
// half-written entry; the last writer wins. An entry that cannot be read or
// decoded counts as a miss and is removed.
//
// A namespace holds a bounded number of entries. When a write exceeds the
// bound, the expired entries go first and then the oldest ones.
package disk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/cache"
)

// The permissions of the cache: private to the user.
const (
	directoryMode = 0o700
	fileMode      = 0o600
)

// extension marks an entry; anything else in a namespace is left alone,
// except for temporary files a crashed writer left behind.
const extension = ".json"

// temporaryPattern names the temporary file an entry is written to.
const temporaryPattern = ".entry-*.tmp"

// staleTemporary is how old a temporary file must be to be swept: far older
// than any write takes.
const staleTemporary = time.Hour

// hashLength is how many bytes of the key's hash name its file.
const hashLength = 16

// entry is the content of an entry's file.
type entry struct {
	// Key is the key the value was stored under. It tells a hash collision
	// from a hit.
	Key string `json:"key"`

	// StoredAt is when the value was stored.
	StoredAt time.Time `json:"storedAt"`

	// ExpiresAt is when the value stops being served.
	ExpiresAt time.Time `json:"expiresAt"`

	// Value is the cached value.
	Value json.RawMessage `json:"value"`
}

// Store is a cache.Store on disk.
type Store struct {
	directory string
	options   options
}

var _ cache.Store = (*Store)(nil)

// New returns a Store that keeps its entries below directory. The directory
// is created on the first write.
func New(directory string, optionFunctions ...Option) *Store {
	return &Store{directory: directory, options: resolveOptions(optionFunctions)}
}

// Location implements cache.Store.
func (store *Store) Location() string {
	return store.directory
}

// Get implements cache.Store.
func (store *Store) Get(ctx context.Context, namespace, key string, target any) bool {
	path, pathErr := store.path(namespace, key)
	if pathErr != nil || ctx.Err() != nil {
		return false
	}

	stored, found := store.read(path)
	if !found || stored.Key != key {
		return false
	}

	if !store.options.clock().Before(stored.ExpiresAt) {
		_ = os.Remove(path)

		return false
	}

	if decodeErr := json.Unmarshal(stored.Value, target); decodeErr != nil {
		_ = os.Remove(path)

		return false
	}

	return true
}

// read loads an entry's file. A file that does not hold an entry is removed.
func (store *Store) read(path string) (entry, bool) {
	data, readErr := os.ReadFile(path) //nolint:gosec // G304: the path is built from the cache directory and a hash
	if readErr != nil {
		return entry{}, false
	}

	var stored entry
	if decodeErr := json.Unmarshal(data, &stored); decodeErr != nil || stored.ExpiresAt.IsZero() {
		_ = os.Remove(path)

		return entry{}, false
	}

	return stored, true
}

// Set implements cache.Store.
func (store *Store) Set(ctx context.Context, namespace, key string, value any, timeToLive time.Duration) humane.Error {
	if interrupted := interruption(ctx); interrupted != nil {
		return interrupted
	}

	path, pathErr := store.path(namespace, key)
	if pathErr != nil {
		return pathErr
	}

	encoded, guardErr := cache.Guard(value, store.options.matcher)
	if guardErr != nil {
		return guardErr
	}

	// A value that is too large or already expired is simply not cached.
	if len(encoded) > store.options.maxValueBytes || timeToLive <= 0 {
		_ = os.Remove(path)

		return nil
	}

	now := store.options.clock()

	data, encodeErr := json.Marshal(entry{Key: key, StoredAt: now, ExpiresAt: now.Add(timeToLive), Value: encoded})
	if encodeErr != nil {
		return humane.Wrap(encodeErr, "The cache entry could not be encoded.", "Report this as a unifi-cli bug.")
	}

	if writeErr := store.write(path, data); writeErr != nil {
		return writeErr
	}

	store.evict(filepath.Dir(path), now)

	return nil
}

// write puts data at path atomically: into a temporary file in the same
// directory, which is then renamed over the entry.
func (store *Store) write(path string, data []byte) humane.Error {
	directory := filepath.Dir(path)
	advice := fmt.Sprintf("Check that %q is writable, or run with `--no-cache`.", store.directory)

	if mkdirErr := os.MkdirAll(directory, directoryMode); mkdirErr != nil {
		return humane.Wrap(mkdirErr, "The cache directory could not be created.", advice)
	}

	temporary, createErr := os.CreateTemp(directory, temporaryPattern)
	if createErr != nil {
		return humane.Wrap(createErr, "The cache entry could not be written.", advice)
	}

	_, writeErr := temporary.Write(data)
	chmodErr := temporary.Chmod(fileMode)
	closeErr := temporary.Close()

	if failure := errors.Join(writeErr, chmodErr, closeErr); failure != nil {
		_ = os.Remove(temporary.Name())

		return humane.Wrap(failure, "The cache entry could not be written.", advice)
	}

	if renameErr := os.Rename(temporary.Name(), path); renameErr != nil {
		_ = os.Remove(temporary.Name())

		return humane.Wrap(renameErr, "The cache entry could not be put in place.", advice)
	}

	return nil
}

// aged is an entry's file with what eviction orders it by.
type aged struct {
	path     string
	storedAt time.Time
}

// evict keeps a namespace within its bound: it removes what a crashed
// writer left behind, then the expired entries, then the oldest ones.
func (store *Store) evict(directory string, now time.Time) {
	files, listErr := os.ReadDir(directory)
	if listErr != nil || len(files) <= store.options.maxEntries {
		return
	}

	kept := []aged{}

	for _, file := range files {
		path := filepath.Join(directory, file.Name())

		if !strings.HasSuffix(file.Name(), extension) {
			if info, infoErr := file.Info(); infoErr == nil && now.Sub(info.ModTime()) > staleTemporary {
				_ = os.Remove(path)
			}

			continue
		}

		stored, found := store.read(path)

		switch {
		case !found:
		case !now.Before(stored.ExpiresAt):
			_ = os.Remove(path)
		default:
			kept = append(kept, aged{path: path, storedAt: stored.StoredAt})
		}
	}

	slices.SortFunc(kept, func(left, right aged) int { return left.storedAt.Compare(right.storedAt) })

	for index := 0; index < len(kept)-store.options.maxEntries; index++ {
		_ = os.Remove(kept[index].path)
	}
}

// Delete implements cache.Store.
func (store *Store) Delete(ctx context.Context, namespace, key string) humane.Error {
	if interrupted := interruption(ctx); interrupted != nil {
		return interrupted
	}

	path, pathErr := store.path(namespace, key)
	if pathErr != nil {
		return pathErr
	}

	if removeErr := os.Remove(path); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
		return humane.Wrap(removeErr, "The cache entry could not be removed.",
			fmt.Sprintf("Delete the directory %q by hand; nothing in it is needed.", store.directory))
	}

	return nil
}

// Clear implements cache.Store.
func (store *Store) Clear(ctx context.Context, namespaces ...string) humane.Error {
	if interrupted := interruption(ctx); interrupted != nil {
		return interrupted
	}

	targets := []string{store.directory}

	if len(namespaces) > 0 {
		targets = targets[:0]

		for _, namespace := range namespaces {
			if nameErr := checkNamespace(namespace); nameErr != nil {
				return nameErr
			}

			targets = append(targets, filepath.Join(store.directory, namespace))
		}
	}

	for _, target := range targets {
		if removeErr := os.RemoveAll(target); removeErr != nil {
			return humane.Wrap(removeErr, "The cache could not be cleared.",
				fmt.Sprintf("Delete the directory %q by hand; nothing in it is needed.", store.directory))
		}
	}

	return nil
}

// interruption refuses to change the cache for a command that was
// interrupted: what it fetched may be incomplete.
func interruption(ctx context.Context) humane.Error {
	if ctx.Err() == nil {
		return nil
	}

	return humane.Wrap(ctx.Err(), "The cache was not changed because the command was interrupted.",
		"Run the command again.")
}

// path returns the file of an entry.
func (store *Store) path(namespace, key string) (string, humane.Error) {
	if nameErr := checkNamespace(namespace); nameErr != nil {
		return "", nameErr
	}

	sum := sha256.Sum256([]byte(key))

	return filepath.Join(store.directory, namespace, hex.EncodeToString(sum[:hashLength])+extension), nil
}

// checkNamespace accepts short names of lowercase letters, digits and
// dashes, which are safe as a directory name on every platform.
func checkNamespace(namespace string) humane.Error {
	valid := namespace != "" && len(namespace) <= 32

	for _, char := range namespace {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '-' {
			valid = false
		}
	}

	if valid {
		return nil
	}

	return humane.Wrap(cache.NamespaceError{Namespace: namespace},
		fmt.Sprintf("%q cannot be used as a cache namespace.", namespace),
		"Use a short name of lowercase letters, digits and dashes.")
}
