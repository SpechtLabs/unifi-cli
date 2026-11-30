// Package chain implements a credential.Store that consults several stores
// in order. unifi-cli chains the environment, the OS keychain and the
// credentials file, so a key in UNIFI_API_KEY wins, the keychain is the
// default home of secrets, and the file takes over on machines without one.
package chain

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/credential"
)

// Name is the backend name of the store.
const Name = "chain"

// options holds the dependencies of a Store.
type options struct {
	logger   *slog.Logger
	setupErr humane.Error
}

// Option configures a Store.
type Option func(*options)

// WithLogger supplies the application log. The store logs which backend
// served or refused a call; it never logs secrets.
func WithLogger(logger *slog.Logger) Option {
	return func(options *options) { options.logger = logger }
}

// WithSetupError records why the chain could not be set up as asked, for
// example because the selection of stores named one that does not exist.
// Constructing the chain still succeeds; every call then fails with this
// error, so the problem surfaces where credentials are first needed.
func WithSetupError(setupErr humane.Error) Option {
	return func(options *options) { options.setupErr = setupErr }
}

// resolveOptions applies the option functions and fills production defaults.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	if resolved.logger == nil {
		resolved.logger = slog.New(slog.DiscardHandler)
	}

	return resolved
}

// Store consults a list of stores in order.
type Store struct {
	stores   []credential.Store
	logger   *slog.Logger
	setupErr humane.Error
}

var _ credential.Store = (*Store)(nil)

// New returns a Store over the given stores, highest priority first. Nil
// stores are skipped.
func New(stores []credential.Store, options ...Option) *Store {
	resolved := resolveOptions(options)

	kept := make([]credential.Store, 0, len(stores))

	for _, store := range stores {
		if store != nil {
			kept = append(kept, store)
		}
	}

	return &Store{stores: kept, logger: resolved.logger, setupErr: resolved.setupErr}
}

// Name implements credential.Store.
func (store *Store) Name() string { return Name }

// Backends returns the names of the chained stores in priority order.
func (store *Store) Backends() []string {
	names := make([]string, 0, len(store.stores))

	for _, backend := range store.stores {
		names = append(names, backend.Name())
	}

	return names
}

// Get implements credential.Store. See Locate.
func (store *Store) Get(ctx context.Context, account string) (credential.Secret, humane.Error) {
	secret, _, locateErr := store.Locate(ctx, account)

	return secret, locateErr
}

// Locate returns the secret of an account together with the name of the
// backend that supplied it. Stores are tried in order; one that has no
// secret for the account or is unavailable passes the question on. Any
// other failure, such as a credentials file with unsafe permissions, stops
// the search so that it is not silently masked.
func (store *Store) Locate(ctx context.Context, account string) (credential.Secret, string, humane.Error) {
	if store.setupErr != nil {
		return credential.Secret{}, "", store.setupErr
	}

	unavailable := []string{}

	for _, backend := range store.stores {
		secret, getErr := backend.Get(ctx, account)
		if getErr == nil {
			store.logger.DebugContext(ctx, "credentials found", "account", account, "store", backend.Name())

			return secret, backend.Name(), nil
		}

		if credential.IsUnavailable(getErr) {
			unavailable = append(unavailable, backend.Name())
		}

		if !skippable(getErr) {
			return credential.Secret{}, "", humane.Wrap(
				getErr,
				fmt.Sprintf("The credentials of account %q could not be read from the %q store.", account, backend.Name()),
				"Resolve the problem below, or set UNIFI_API_KEY to bypass the stored credentials.",
			)
		}

		store.logger.DebugContext(ctx, "credential store skipped", "account", account, "store", backend.Name(), "reason", getErr.Error())
	}

	return credential.Secret{}, "", store.notFound(account, unavailable)
}

// Set implements credential.Store. See Put.
func (store *Store) Set(ctx context.Context, account string, secret credential.Secret) humane.Error {
	_, putErr := store.Put(ctx, account, secret)

	return putErr
}

// Put stores the secret of an account in the first store that accepts it
// and returns that store's name, so the caller can tell the user where the
// credentials went. Read-only stores are skipped; an unavailable store, such
// as a keychain on a headless machine, falls back to the next one.
func (store *Store) Put(ctx context.Context, account string, secret credential.Secret) (string, humane.Error) {
	if store.setupErr != nil {
		return "", store.setupErr
	}

	var lastErr humane.Error

	for _, backend := range store.stores {
		setErr := backend.Set(ctx, account, secret)
		if setErr == nil {
			store.logger.InfoContext(ctx, "credentials stored", "account", account, "store", backend.Name())

			return backend.Name(), nil
		}

		if credential.IsReadOnly(setErr) {
			continue
		}

		if !credential.IsUnavailable(setErr) {
			return "", humane.Wrap(
				setErr,
				fmt.Sprintf("The credentials of account %q could not be stored in the %q store.", account, backend.Name()),
				"Resolve the problem below, or set UNIFI_API_KEY to use an API key without storing it.",
			)
		}

		store.logger.WarnContext(ctx, "credential store unavailable, trying the next one", "account", account, "store", backend.Name())
		lastErr = setErr
	}

	return "", store.nowhereToStore(account, lastErr)
}

// Delete implements credential.Store. It removes the account's secret from
// every writable store that holds one, so that a sign-out leaves no stale
// copy behind in a lower-priority store. It fails with a cause of
// NotFoundError when no store held a secret.
func (store *Store) Delete(ctx context.Context, account string) humane.Error {
	if store.setupErr != nil {
		return store.setupErr
	}

	deleted := 0
	unavailable := []string{}

	for _, backend := range store.stores {
		deleteErr := backend.Delete(ctx, account)
		if deleteErr == nil {
			store.logger.InfoContext(ctx, "credentials deleted", "account", account, "store", backend.Name())
			deleted++

			continue
		}

		if credential.IsUnavailable(deleteErr) {
			unavailable = append(unavailable, backend.Name())
		}

		if !skippable(deleteErr) && !credential.IsReadOnly(deleteErr) {
			return humane.Wrap(
				deleteErr,
				fmt.Sprintf("The credentials of account %q could not be deleted from the %q store.", account, backend.Name()),
				"Resolve the problem below and run the command again.",
			)
		}
	}

	if deleted == 0 {
		return store.notFound(account, unavailable)
	}

	return nil
}

// skippable reports whether a failure means "ask the next store".
func skippable(err error) bool {
	return credential.IsNotFound(err) || credential.IsUnavailable(err)
}

// notFound builds the failure for an account no store knows.
func (store *Store) notFound(account string, unavailable []string) humane.Error {
	advice := []string{
		"Run `unifi login` to sign in and store credentials.",
		"Or set UNIFI_API_KEY to use an API key without storing it.",
	}

	if len(unavailable) > 0 {
		advice = append(advice, fmt.Sprintf(
			"The %s credential store could not be reached; if you signed in before, unlock the keychain and retry, or run `UNIFI_CREDENTIAL_STORE=file unifi login`.",
			strings.Join(unavailable, ", "),
		))
	}

	return humane.Wrap(
		credential.NotFoundError{Account: account},
		fmt.Sprintf("No credentials were found for account %q.", account),
		advice...,
	)
}

// nowhereToStore builds the failure of a Put that no store accepted.
func (store *Store) nowhereToStore(account string, lastErr humane.Error) humane.Error {
	message := fmt.Sprintf("No credential store could keep the credentials of account %q.", account)
	advice := []string{
		"Set UNIFI_API_KEY to use an API key without storing it.",
		"Or run `UNIFI_CREDENTIAL_STORE=file unifi login` to keep the credentials in a file only you can read.",
	}

	if lastErr == nil {
		return humane.Wrap(credential.ReadOnlyError{Store: Name}, message, advice...)
	}

	return humane.Wrap(lastErr, message, advice...)
}
