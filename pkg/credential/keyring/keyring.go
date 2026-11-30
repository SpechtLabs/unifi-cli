// Package keyring implements credential.Store on top of the operating
// system's keychain: the macOS Keychain, the Secret Service on Linux and the
// Windows Credential Manager.
//
// Every account is one keychain entry under the service name "unifi-cli".
// The entry's value is the JSON encoding of the credential.Secret.
//
// A keychain can block: macOS without a default keychain, or a locked one,
// raises a dialog and waits for it. Every call is therefore bounded by a
// timeout, after which the store reports itself unavailable, so that a chain
// of stores falls back to the next one.
//
// A call that is abandoned this way cannot be canceled and may still
// complete later: a write may reach the keychain after the caller already
// stored the secret elsewhere. The store logs both the abandonment and the
// late completion at warn level with the account name. The late copy does
// no harm, because the chain of stores stamps every secret and lets the one
// stored last win.
package keyring

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	gokeyring "github.com/zalando/go-keyring"

	"github.com/spechtlabs/unifi-cli/pkg/credential"
)

const (
	// Name is the backend name of the store.
	Name = "keyring"

	// DefaultService is the service name the keychain entries are filed
	// under.
	DefaultService = "unifi-cli"

	// DefaultTimeout bounds one call to the keychain.
	DefaultTimeout = 3 * time.Second
)

// Backend is the keychain a Store talks to: the three calls of
// github.com/zalando/go-keyring. Tests replace it to simulate a keychain
// that blocks or fails.
type Backend struct {
	// Get returns the value of an entry, or gokeyring.ErrNotFound.
	Get func(service, account string) (string, error)

	// Set creates or replaces an entry.
	Set func(service, account, value string) error

	// Delete removes an entry, or returns gokeyring.ErrNotFound.
	Delete func(service, account string) error
}

// options holds the settings of a Store.
type options struct {
	service string
	backend Backend
	timeout time.Duration
	logger  *slog.Logger
}

// Option configures a Store.
type Option func(*options)

// WithService replaces the service name the entries are filed under.
func WithService(service string) Option {
	return func(options *options) { options.service = service }
}

// WithBackend replaces the keychain the store talks to. Calls that are left
// nil keep talking to the OS keychain.
func WithBackend(backend Backend) Option {
	return func(options *options) { options.backend = backend }
}

// WithTimeout sets how long one call to the keychain may take before the
// store reports itself unavailable. Values of zero or less fall back to
// DefaultTimeout.
func WithTimeout(timeout time.Duration) Option {
	return func(options *options) { options.timeout = timeout }
}

// WithLogger supplies the application log. The store logs keychain calls
// it gave up waiting for; it never logs secrets.
func WithLogger(logger *slog.Logger) Option {
	return func(options *options) { options.logger = logger }
}

// resolveOptions applies the option functions and fills production defaults.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	if resolved.service == "" {
		resolved.service = DefaultService
	}

	if resolved.backend.Get == nil {
		resolved.backend.Get = gokeyring.Get
	}

	if resolved.backend.Set == nil {
		resolved.backend.Set = gokeyring.Set
	}

	if resolved.backend.Delete == nil {
		resolved.backend.Delete = gokeyring.Delete
	}

	if resolved.timeout <= 0 {
		resolved.timeout = DefaultTimeout
	}

	if resolved.logger == nil {
		resolved.logger = slog.New(slog.DiscardHandler)
	}

	return resolved
}

// Store keeps secrets in the OS keychain.
type Store struct {
	service string
	backend Backend
	timeout time.Duration
	logger  *slog.Logger
}

var _ credential.Store = (*Store)(nil)

// New returns a Store backed by the OS keychain.
func New(options ...Option) *Store {
	resolved := resolveOptions(options)

	return &Store{service: resolved.service, backend: resolved.backend, timeout: resolved.timeout, logger: resolved.logger}
}

// Name implements credential.Store.
func (store *Store) Name() string { return Name }

// Get implements credential.Store.
func (store *Store) Get(ctx context.Context, account string) (credential.Secret, humane.Error) {
	if cancelErr := canceled(ctx); cancelErr != nil {
		return credential.Secret{}, cancelErr
	}

	encoded, getErr := store.call(ctx, account, verbRead, func() (string, error) {
		return store.backend.Get(store.service, account)
	})
	if getErr != nil {
		return credential.Secret{}, getErr
	}

	secret := credential.Secret{}
	if decodeErr := json.Unmarshal([]byte(encoded), &secret); decodeErr != nil {
		// The decoder's message may quote the stored value, so the cause
		// is deliberately dropped: secrets never reach logs or terminals.
		return credential.Secret{}, humane.New(
			fmt.Sprintf("The keychain entry for account %q is not in the format unifi-cli writes.", account),
			"Run `unifi login` again to replace the entry.",
			fmt.Sprintf("Or delete the entry for service %q in your keychain application.", store.service),
		)
	}

	return secret, nil
}

// Set implements credential.Store.
func (store *Store) Set(ctx context.Context, account string, secret credential.Secret) humane.Error {
	if cancelErr := canceled(ctx); cancelErr != nil {
		return cancelErr
	}

	encoded, encodeErr := json.Marshal(secret) //nolint:gosec // G117: the secret is serialized for the OS keychain, which is where it is meant to live
	if encodeErr != nil {
		return humane.New(
			fmt.Sprintf("The credentials of account %q could not be encoded.", account),
			"Report this at https://github.com/spechtlabs/unifi-cli/issues; it is a bug in unifi-cli.",
		)
	}

	_, setErr := store.call(ctx, account, verbWrite, func() (string, error) {
		return "", store.backend.Set(store.service, account, string(encoded))
	})

	return setErr
}

// Delete implements credential.Store.
func (store *Store) Delete(ctx context.Context, account string) humane.Error {
	if cancelErr := canceled(ctx); cancelErr != nil {
		return cancelErr
	}

	_, deleteErr := store.call(ctx, account, verbDelete, func() (string, error) {
		return "", store.backend.Delete(store.service, account)
	})

	return deleteErr
}

// The verbs that name a keychain call in messages.
const (
	verbRead   = "read"
	verbWrite  = "write"
	verbDelete = "delete"
)

// answer is what one keychain call returned.
type answer struct {
	value string
	err   error
}

// call runs one keychain call and waits for it no longer than the store's
// timeout or the caller's context allow.
//
// The keychain libraries offer no way to cancel a call, so one that blocks
// is abandoned: its goroutine ends when the keychain finally answers, sees
// that nobody is waiting any more, logs that the call completed late and
// drops the answer. It cannot reach the caller, who has already been told
// that the keychain is unavailable.
func (store *Store) call(ctx context.Context, account string, verb string, operation func() (string, error)) (string, humane.Error) {
	waiting, stopWaiting := context.WithTimeout(ctx, store.timeout)
	defer stopWaiting()

	answers := make(chan answer)

	go func() {
		value, err := operation()

		select {
		case answers <- answer{value: value, err: err}:
		case <-waiting.Done():
			// The log carries the account and the outcome only: the value
			// and the backend's own message may hold the secret.
			store.logger.Warn("keychain call completed after it was abandoned; a late write may leave a copy of the credentials in the keychain",
				"account", account, "operation", verb, "succeeded", err == nil)
		}
	}()

	select {
	case got := <-answers:
		if got.err != nil {
			return "", store.translate(got.err, account, verb)
		}

		return got.value, nil
	case <-waiting.Done():
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", humane.Wrap(
			ctxErr,
			fmt.Sprintf("The keychain was asked to %s the credentials of account %q, but the operation was canceled before it answered.", verb, account),
			"Run the command again and let it finish.",
		)
	}

	store.logger.WarnContext(ctx, "keychain call abandoned after the timeout; it may still complete later",
		"account", account, "operation", verb, "timeout", store.timeout.String())

	return "", store.timedOut(account, verb)
}

// timedOut builds the failure of a keychain that did not answer in time. Its
// cause marks the store as unavailable, so a chain moves on to the next one.
func (store *Store) timedOut(account string, verb string) humane.Error {
	return humane.Wrap(
		credential.UnavailableError{Store: Name},
		fmt.Sprintf("The system keychain did not answer within %s when asked to %s the credentials of account %q.", store.timeout, verb, account),
		"Answer the keychain's dialog if one is open, or unlock the keychain, and retry.",
		"Run `UNIFI_CREDENTIAL_STORE=file unifi login` to keep the credentials in a file and leave the keychain alone.",
		"On a headless machine or in CI, set UNIFI_API_KEY to use an API key without storing it.",
	)
}

// translate maps a go-keyring failure to a humane error with a typed cause.
func (store *Store) translate(err error, account string, verb string) humane.Error {
	switch {
	case errors.Is(err, gokeyring.ErrNotFound):
		return humane.Wrap(
			credential.NotFoundError{Account: account},
			fmt.Sprintf("The keychain has no entry for account %q.", account),
			"Run `unifi login` to sign in and store credentials.",
			"Or set UNIFI_API_KEY to use an API key without storing it.",
		)
	case errors.Is(err, gokeyring.ErrSetDataTooBig):
		return humane.Wrap(
			err,
			fmt.Sprintf("The credentials of account %q are too large for the keychain.", account),
			"Run `unifi login --api-key` so only the API key is stored, without a session cookie.",
			"Or run `UNIFI_CREDENTIAL_STORE=file unifi login` to keep the credentials in a file instead.",
		)
	default:
		// The backend's own message is kept out of the chain on purpose:
		// some keychain helpers echo their arguments. The typed cause is
		// all a caller needs to fall back to another store.
		return humane.Wrap(
			credential.UnavailableError{Store: Name},
			fmt.Sprintf("The system keychain could not be used to %s the credentials of account %q.", verb, account),
			"Unlock the keychain (on Linux, make sure a Secret Service such as GNOME Keyring or KWallet is running) and retry.",
			"On a headless machine or in CI, set UNIFI_API_KEY or run `UNIFI_CREDENTIAL_STORE=file unifi login`.",
		)
	}
}

// canceled reports a context that ended before the keychain was touched.
func canceled(ctx context.Context) humane.Error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return humane.Wrap(
			ctxErr,
			"The keychain was not accessed because the operation was canceled.",
			"Run the command again and let it finish.",
		)
	}

	return nil
}
