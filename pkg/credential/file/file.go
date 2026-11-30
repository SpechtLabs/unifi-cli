// Package file implements credential.Store on top of a YAML file that only
// its owner can read. It exists for headless Linux machines and CI runners,
// where no keychain is available.
//
// The file looks like this:
//
//	accounts:
//	  home:
//	    apiKey: …
//
// The store creates the file with 0600 permissions (and its directory with
// 0700) and refuses to read a file that the group or others can access.
// Windows has no such permission bits, so the check is skipped there.
//
// Several unifi processes may change the file at the same time, for example
// two `unifi login` runs. Every change therefore happens under an advisory
// lock: a file named like the credentials file with ".lock" appended,
// created exclusively and removed afterwards. A process that finds the lock
// taken retries for a few seconds; a lock older than half a minute belongs
// to a process that died and is taken over. Reading needs no lock, because
// the credentials file is replaced atomically.
package file

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.yaml.in/yaml/v4"

	"github.com/spechtlabs/unifi-cli/pkg/credential"
)

const (
	// Name is the backend name of the store.
	Name = "file"

	// fileMode is the permission of the credentials file.
	fileMode fs.FileMode = 0o600

	// directoryMode is the permission of a directory the store creates.
	directoryMode fs.FileMode = 0o700

	// exposedBits are the permission bits no credentials file may have.
	exposedBits fs.FileMode = 0o077

	// lockSuffix is appended to the credentials file's path to name its
	// lock file.
	lockSuffix = ".lock"

	// DefaultLockTimeout is how long a change waits for another process to
	// release the lock before it gives up.
	DefaultLockTimeout = 5 * time.Second

	// DefaultStaleLockAge is the age from which a lock is taken for the
	// leftover of a process that died. A change holds the lock for
	// milliseconds, so half a minute leaves a wide margin.
	DefaultStaleLockAge = 30 * time.Second

	// lockRetryInterval is the pause between two attempts to take the lock.
	lockRetryInterval = 20 * time.Millisecond
)

// options holds the settings of a Store.
type options struct {
	lockTimeout  time.Duration
	staleLockAge time.Duration
	clock        func() time.Time
}

// Option configures a Store.
type Option func(*options)

// WithLockTimeout sets how long a change waits for the lock. Values of zero
// or less fall back to DefaultLockTimeout.
func WithLockTimeout(timeout time.Duration) Option {
	return func(options *options) { options.lockTimeout = timeout }
}

// WithStaleLockAge sets the age from which a lock is taken over. Values of
// zero or less fall back to DefaultStaleLockAge.
func WithStaleLockAge(age time.Duration) Option {
	return func(options *options) { options.staleLockAge = age }
}

// WithClock supplies the clock that judges the age of a lock.
func WithClock(clock func() time.Time) Option {
	return func(options *options) { options.clock = clock }
}

// resolveOptions applies the option functions and fills production defaults.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	if resolved.lockTimeout <= 0 {
		resolved.lockTimeout = DefaultLockTimeout
	}

	if resolved.staleLockAge <= 0 {
		resolved.staleLockAge = DefaultStaleLockAge
	}

	if resolved.clock == nil {
		resolved.clock = time.Now
	}

	return resolved
}

// document is the on-disk layout of the credentials file.
type document struct {
	// Accounts maps an account name to its secret.
	Accounts map[string]credential.Secret `yaml:"accounts"`
}

// Store keeps secrets in a YAML file.
type Store struct {
	path         string
	lockTimeout  time.Duration
	staleLockAge time.Duration
	clock        func() time.Time

	// mutex serializes the calls of this process; the lock file serializes
	// changes across processes.
	mutex sync.Mutex
}

var _ credential.Store = (*Store)(nil)

// New returns a Store that keeps its secrets in the file at path. The file
// and its directory are created on the first Set. An empty path is reported
// on first use.
func New(path string, optionFunctions ...Option) *Store {
	resolved := resolveOptions(optionFunctions)

	return &Store{
		path:         path,
		lockTimeout:  resolved.lockTimeout,
		staleLockAge: resolved.staleLockAge,
		clock:        resolved.clock,
	}
}

// Name implements credential.Store.
func (store *Store) Name() string { return Name }

// Path returns the location of the credentials file.
func (store *Store) Path() string { return store.path }

// Get implements credential.Store.
func (store *Store) Get(ctx context.Context, account string) (credential.Secret, humane.Error) {
	if cancelErr := canceled(ctx); cancelErr != nil {
		return credential.Secret{}, cancelErr
	}

	store.mutex.Lock()
	defer store.mutex.Unlock()

	loaded, loadErr := store.load()
	if loadErr != nil {
		return credential.Secret{}, loadErr
	}

	secret, found := loaded.Accounts[account]
	if !found {
		return credential.Secret{}, store.notFound(account)
	}

	return secret, nil
}

// Set implements credential.Store.
func (store *Store) Set(ctx context.Context, account string, secret credential.Secret) humane.Error {
	return store.update(ctx, func(loaded *document) humane.Error {
		if loaded.Accounts == nil {
			loaded.Accounts = map[string]credential.Secret{}
		}

		loaded.Accounts[account] = secret

		return nil
	})
}

// Delete implements credential.Store.
func (store *Store) Delete(ctx context.Context, account string) humane.Error {
	return store.update(ctx, func(loaded *document) humane.Error {
		if _, found := loaded.Accounts[account]; !found {
			return store.notFound(account)
		}

		delete(loaded.Accounts, account)

		return nil
	})
}

// update reads the credentials file, applies change and writes the result,
// all under the lock file, so that no other process can change the file in
// between and lose this update or have its own lost. A change that fails
// leaves the file untouched.
func (store *Store) update(ctx context.Context, change func(loaded *document) humane.Error) humane.Error {
	if cancelErr := canceled(ctx); cancelErr != nil {
		return cancelErr
	}

	store.mutex.Lock()
	defer store.mutex.Unlock()

	if store.path == "" {
		return noPath()
	}

	unlock, lockErr := store.lock(ctx)
	if lockErr != nil {
		return lockErr
	}

	defer unlock()

	loaded, loadErr := store.load()
	if loadErr != nil {
		return loadErr
	}

	if changeErr := change(&loaded); changeErr != nil {
		return changeErr
	}

	return store.save(loaded)
}

// lock takes the lock file and returns the function that releases it. It
// retries while another process holds the lock, takes over a lock that is
// older than the stale age, and gives up after the lock timeout or when ctx
// ends.
func (store *Store) lock(ctx context.Context) (func(), humane.Error) {
	lockPath := store.path + lockSuffix

	if mkdirErr := os.MkdirAll(filepath.Dir(store.path), directoryMode); mkdirErr != nil {
		return nil, store.unwritable(mkdirErr)
	}

	waiting, stopWaiting := context.WithTimeout(ctx, store.lockTimeout)
	defer stopWaiting()

	for {
		created, createErr := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fileMode) //nolint:gosec // G304: the lock lives next to the credentials file the user configured
		if createErr == nil {
			// The process ID only helps a human who finds the file.
			_, _ = created.WriteString(strconv.Itoa(os.Getpid()) + "\n")
			_ = created.Close()

			return func() { _ = os.Remove(lockPath) }, nil
		}

		if !errors.Is(createErr, fs.ErrExist) {
			return nil, store.unwritable(createErr)
		}

		if store.removeStaleLock(lockPath) {
			continue
		}

		if !pause(waiting, lockRetryInterval) {
			return nil, store.lockFailure(ctx, lockPath)
		}
	}
}

// pause waits for the given time and reports whether ctx is still alive
// afterwards.
func pause(ctx context.Context, duration time.Duration) bool {
	sleeping, wake := context.WithTimeout(ctx, duration)
	defer wake()

	<-sleeping.Done()

	return ctx.Err() == nil
}

// removeStaleLock removes a lock that is older than the stale age and
// reports whether it did. The lock is renamed first, which only one of
// several waiting processes can do, so they do not remove each other's
// fresh locks.
func (store *Store) removeStaleLock(lockPath string) bool {
	info, statErr := os.Stat(lockPath)
	if statErr != nil || store.clock().Sub(info.ModTime()) < store.staleLockAge {
		return false
	}

	graveyard := lockPath + ".stale-" + strconv.Itoa(os.Getpid())
	if renameErr := os.Rename(lockPath, graveyard); renameErr != nil {
		return false
	}

	_ = os.Remove(graveyard)

	return true
}

// lockFailure builds the failure of a change that never got the lock.
func (store *Store) lockFailure(ctx context.Context, lockPath string) humane.Error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return humane.Wrap(
			ctxErr,
			"The credentials file was not changed because the operation was canceled while waiting for its lock.",
			"Run the command again and let it finish.",
		)
	}

	return humane.New(
		fmt.Sprintf("The credentials file %q is locked by another unifi process and stayed locked for %s.", store.path, store.lockTimeout),
		"Wait for the other `unifi login` or `unifi logout` to finish and run the command again.",
		fmt.Sprintf("If no other unifi process is running, remove the leftover lock with `rm %s`.", lockPath),
	)
}

// noPath reports a store that was configured without a file.
func noPath() humane.Error {
	return humane.New(
		"The credentials file has no path.",
		"Report this at https://github.com/spechtlabs/unifi-cli/issues; the file store was configured without a location.",
	)
}

// load reads the credentials file. A missing file is an empty document.
func (store *Store) load() (document, humane.Error) {
	if store.path == "" {
		return document{}, noPath()
	}

	info, statErr := os.Stat(store.path)
	if errors.Is(statErr, fs.ErrNotExist) {
		return document{}, nil
	}

	if statErr != nil {
		return document{}, store.unreadable(statErr)
	}

	if permissionErr := store.checkPermissions(info); permissionErr != nil {
		return document{}, permissionErr
	}

	content, readErr := os.ReadFile(store.path)
	if readErr != nil {
		return document{}, store.unreadable(readErr)
	}

	loaded := document{}
	if parseErr := yaml.Unmarshal(content, &loaded); parseErr != nil {
		// The parser's message can quote file content, so it is dropped:
		// secrets never reach logs or terminals.
		return document{}, humane.New(
			fmt.Sprintf("The credentials file %q is not valid YAML.", store.path),
			"Fix the file by hand: it must contain a top-level `accounts:` mapping.",
			fmt.Sprintf("Or remove it with `rm %s` and run `UNIFI_CREDENTIAL_STORE=file unifi login` again.", store.path),
		)
	}

	return loaded, nil
}

// checkPermissions refuses a file or path others could read.
func (store *Store) checkPermissions(info fs.FileInfo) humane.Error {
	if info.IsDir() {
		return humane.New(
			fmt.Sprintf("The credentials path %q is a directory, not a file.", store.path),
			"Point the credential store at a file, or remove the directory.",
		)
	}

	if runtime.GOOS == "windows" {
		return nil
	}

	mode := info.Mode().Perm()
	if mode&exposedBits == 0 {
		return nil
	}

	return humane.New(
		fmt.Sprintf("The credentials file %q is readable by other users (mode %04o).", store.path, mode),
		fmt.Sprintf("Restrict it to your user with `chmod 600 %s`.", store.path),
		"Then rotate the API key in the UniFi console, because other users of this machine may have read it.",
	)
}

// save writes the document atomically: to a temporary file in the same
// directory first, then renamed over the credentials file.
func (store *Store) save(updated document) humane.Error {
	content, encodeErr := yaml.Marshal(updated)
	if encodeErr != nil {
		return humane.New(
			"The credentials could not be encoded as YAML.",
			"Report this at https://github.com/spechtlabs/unifi-cli/issues; it is a bug in unifi-cli.",
		)
	}

	directory := filepath.Dir(store.path)
	if mkdirErr := os.MkdirAll(directory, directoryMode); mkdirErr != nil {
		return store.unwritable(mkdirErr)
	}

	temporary, createErr := os.CreateTemp(directory, ".credentials-*.tmp")
	if createErr != nil {
		return store.unwritable(createErr)
	}

	// writeAndClose closes the file and reports a failed close; this second
	// close only covers the paths that return early and is otherwise a no-op.
	defer func() { _ = temporary.Close() }()

	if writeErr := store.writeAndClose(temporary, content); writeErr != nil {
		_ = os.Remove(temporary.Name())

		return writeErr
	}

	if renameErr := os.Rename(temporary.Name(), store.path); renameErr != nil {
		_ = os.Remove(temporary.Name())

		return store.unwritable(renameErr)
	}

	return nil
}

// writeAndClose writes content to an owner-only file and closes it.
func (store *Store) writeAndClose(file *os.File, content []byte) humane.Error {
	// CreateTemp already creates the file with 0600; Chmod makes that
	// independent of the platform's defaults.
	if chmodErr := file.Chmod(fileMode); chmodErr != nil && runtime.GOOS != "windows" {
		return store.unwritable(chmodErr)
	}

	if _, writeErr := file.Write(content); writeErr != nil {
		return store.unwritable(writeErr)
	}

	if closeErr := file.Close(); closeErr != nil {
		return store.unwritable(closeErr)
	}

	return nil
}

// canceled reports a context that ended before the file was touched.
func canceled(ctx context.Context) humane.Error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return humane.Wrap(
			ctxErr,
			"The credentials file was not accessed because the operation was canceled.",
			"Run the command again and let it finish.",
		)
	}

	return nil
}

// notFound builds the failure for an account the file does not hold.
func (store *Store) notFound(account string) humane.Error {
	return humane.Wrap(
		credential.NotFoundError{Account: account},
		fmt.Sprintf("The credentials file %q has no entry for account %q.", store.path, account),
		"Run `UNIFI_CREDENTIAL_STORE=file unifi login` to sign in and store credentials.",
		"Or set UNIFI_API_KEY to use an API key without storing it.",
	)
}

// unreadable wraps a failure to read the credentials file.
func (store *Store) unreadable(cause error) humane.Error {
	return humane.Wrap(
		cause,
		fmt.Sprintf("The credentials file %q could not be read.", store.path),
		fmt.Sprintf("Check that your user owns the file and may read it: `ls -l %s`.", store.path),
		"Or set UNIFI_API_KEY to use an API key without the file.",
	)
}

// unwritable wraps a failure to write the credentials file.
func (store *Store) unwritable(cause error) humane.Error {
	return humane.Wrap(
		cause,
		fmt.Sprintf("The credentials file %q could not be written.", store.path),
		fmt.Sprintf("Check that the directory %q exists, is writable by your user and has free space.", filepath.Dir(store.path)),
		"Or set UNIFI_API_KEY to use an API key without storing it.",
	)
}
