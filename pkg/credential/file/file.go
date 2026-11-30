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
package file

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.yaml.in/yaml/v3"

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
)

// document is the on-disk layout of the credentials file.
type document struct {
	// Accounts maps an account name to its secret.
	Accounts map[string]credential.Secret `yaml:"accounts"`
}

// Store keeps secrets in a YAML file.
type Store struct {
	path  string
	mutex sync.Mutex
}

var _ credential.Store = (*Store)(nil)

// New returns a Store that keeps its secrets in the file at path. The file
// and its directory are created on the first Set. An empty path is reported
// on first use.
func New(path string) *Store {
	return &Store{path: path}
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
	if cancelErr := canceled(ctx); cancelErr != nil {
		return cancelErr
	}

	store.mutex.Lock()
	defer store.mutex.Unlock()

	loaded, loadErr := store.load()
	if loadErr != nil {
		return loadErr
	}

	if loaded.Accounts == nil {
		loaded.Accounts = map[string]credential.Secret{}
	}

	loaded.Accounts[account] = secret

	return store.save(loaded)
}

// Delete implements credential.Store.
func (store *Store) Delete(ctx context.Context, account string) humane.Error {
	if cancelErr := canceled(ctx); cancelErr != nil {
		return cancelErr
	}

	store.mutex.Lock()
	defer store.mutex.Unlock()

	loaded, loadErr := store.load()
	if loadErr != nil {
		return loadErr
	}

	if _, found := loaded.Accounts[account]; !found {
		return store.notFound(account)
	}

	delete(loaded.Accounts, account)

	return store.save(loaded)
}

// load reads the credentials file. A missing file is an empty document.
func (store *Store) load() (document, humane.Error) {
	if store.path == "" {
		return document{}, humane.New(
			"The credentials file has no path.",
			"Report this at https://github.com/spechtlabs/unifi-cli/issues; the file store was configured without a location.",
		)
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
