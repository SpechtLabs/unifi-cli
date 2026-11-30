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
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/credential"
)

// Name is the backend name of the store.
const Name = "chain"

// options holds the dependencies of a Store.
type options struct {
	logger   *slog.Logger
	setupErr humane.Error
	clock    func() time.Time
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

// WithClock supplies the clock that stamps stored secrets.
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

	if resolved.logger == nil {
		resolved.logger = slog.New(slog.DiscardHandler)
	}

	if resolved.clock == nil {
		resolved.clock = time.Now
	}

	return resolved
}

// Store consults a list of stores in order.
type Store struct {
	stores   []credential.Store
	logger   *slog.Logger
	setupErr humane.Error
	clock    func() time.Time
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

	return &Store{stores: kept, logger: resolved.logger, setupErr: resolved.setupErr, clock: resolved.clock}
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

// located is a secret together with the store that holds it.
type located struct {
	secret  credential.Secret
	backend credential.Store
}

// Locate returns the secret of an account together with the name of the
// backend that supplied it. Which store wins is decided by three rules, in
// this order:
//
//  1. Stores are asked in priority order, and a read-only store (the
//     environment) that has a secret wins outright.
//  2. Among the other stores the secret that was stored last wins, judged
//     by the UpdatedAt stamp Put sets. A copy left behind in a
//     higher-priority store, for example in a keychain that was locked
//     when the secret was replaced, therefore loses to the newer one.
//  3. Secrets with the same stamp, and secrets without one, go to the
//     higher-priority store.
//
// A store that has no secret for the account or is unavailable passes the
// question on. Any other failure, such as a credentials file with unsafe
// permissions, stops the search so that it is not silently masked, unless a
// higher-priority store already answered: then it is logged and ignored.
func (store *Store) Locate(ctx context.Context, account string) (credential.Secret, string, humane.Error) {
	if store.setupErr != nil {
		return credential.Secret{}, "", store.setupErr
	}

	var winner *located

	unavailable := []string{}

	for _, backend := range store.stores {
		secret, getErr := backend.Get(ctx, account)
		if getErr != nil {
			if stop := store.readFailure(ctx, account, backend, getErr, winner != nil, &unavailable); stop != nil {
				return credential.Secret{}, "", stop
			}

			continue
		}

		winner = store.newer(ctx, account, winner, &located{secret: secret, backend: backend})

		if isReadOnly(backend) && winner.backend == backend {
			break
		}
	}

	if winner == nil {
		return credential.Secret{}, "", store.notFound(account, unavailable)
	}

	store.logger.DebugContext(ctx, "credentials found", "account", account, "store", winner.backend.Name())

	return winner.secret, winner.backend.Name(), nil
}

// readFailure handles a store that could not supply a secret. It returns the
// error that ends the search, or nil when the next store should be asked.
func (store *Store) readFailure(ctx context.Context, account string, backend credential.Store, getErr humane.Error, answered bool, unavailable *[]string) humane.Error {
	if credential.IsUnavailable(getErr) {
		*unavailable = append(*unavailable, backend.Name())
	}

	if skippable(getErr) {
		store.logger.DebugContext(ctx, "credential store skipped", "account", account, "store", backend.Name(), "reason", getErr.Error())

		return nil
	}

	if answered {
		store.logger.WarnContext(ctx, "credential store could not be checked for a newer copy", "account", account, "store", backend.Name(), "reason", getErr.Error())

		return nil
	}

	return humane.Wrap(
		getErr,
		fmt.Sprintf("The credentials of account %q could not be read from the %q store.", account, backend.Name()),
		"Resolve the problem the store reports, or set UNIFI_API_KEY to bypass the stored credentials.",
	)
}

// newer returns the candidate when it was stored after the current winner,
// and the current winner otherwise. The first secret found is the winner
// until a later-stored one turns up.
func (store *Store) newer(ctx context.Context, account string, current *located, candidate *located) *located {
	if current == nil {
		return candidate
	}

	if !candidate.secret.UpdatedAt.After(current.secret.UpdatedAt) {
		return current
	}

	store.logger.WarnContext(ctx, "stale credentials ignored in favor of a newer copy",
		"account", account, "stale_store", current.backend.Name(), "store", candidate.backend.Name())

	return candidate
}

// readOnlyStore is implemented by stores that never accept a write.
type readOnlyStore interface {
	ReadOnly() bool
}

// isReadOnly reports whether a store declares itself read-only.
func isReadOnly(backend credential.Store) bool {
	declared, declares := backend.(readOnlyStore)

	return declares && declared.ReadOnly()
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
//
// Put stamps the secret's UpdatedAt with the current time, whatever the
// caller put there, and then removes the account from every other store
// that holds it, so that no stale copy outranks the new secret. The cleanup
// is best effort: a store that cannot be cleaned, such as a locked
// keychain, is logged and never fails the Put, and Locate ignores its older
// copy.
func (store *Store) Put(ctx context.Context, account string, secret credential.Secret) (string, humane.Error) {
	if store.setupErr != nil {
		return "", store.setupErr
	}

	secret.UpdatedAt = store.clock().UTC().Round(0)

	var lastErr humane.Error

	for index, backend := range store.stores {
		setErr := backend.Set(ctx, account, secret)
		if setErr == nil {
			store.logger.InfoContext(ctx, "credentials stored", "account", account, "store", backend.Name())
			store.removeOtherCopies(ctx, account, index)

			return backend.Name(), nil
		}

		if credential.IsReadOnly(setErr) {
			continue
		}

		if !credential.IsUnavailable(setErr) {
			return "", humane.Wrap(
				setErr,
				fmt.Sprintf("The credentials of account %q could not be stored in the %q store.", account, backend.Name()),
				"Resolve the problem the store reports, or set UNIFI_API_KEY to use an API key without storing it.",
			)
		}

		store.logger.WarnContext(ctx, "credential store unavailable, trying the next one", "account", account, "store", backend.Name())
		lastErr = setErr
	}

	return "", store.nowhereToStore(account, lastErr)
}

// removeOtherCopies deletes the account from every store but the one at
// index kept, which just received the current secret.
func (store *Store) removeOtherCopies(ctx context.Context, account string, kept int) {
	for index, backend := range store.stores {
		if index == kept || isReadOnly(backend) {
			continue
		}

		deleteErr := backend.Delete(ctx, account)

		switch {
		case deleteErr == nil:
			store.logger.InfoContext(ctx, "stale credentials removed", "account", account, "store", backend.Name())
		case credential.IsNotFound(deleteErr), credential.IsReadOnly(deleteErr):
		default:
			store.logger.WarnContext(ctx, "stale credentials could not be removed and are ignored from now on",
				"account", account, "store", backend.Name(), "reason", deleteErr.Error())
		}
	}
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
				"Resolve the problem the store reports and run the command again.",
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
