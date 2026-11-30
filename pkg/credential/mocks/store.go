// Package mocks holds the hand-written mock of credential.Store.
package mocks

import (
	"context"
	"sync"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/credential"
)

// DefaultName is the backend name a Store reports when StoreName is empty.
const DefaultName = "mock"

// Call is one recorded invocation of a Store method.
type Call struct {
	// Method is the name of the invoked method: "Get", "Set" or "Delete".
	Method string

	// Account is the account the call named.
	Account string

	// Secret is the secret passed to Set; zero for other methods.
	Secret credential.Secret
}

// Store is an in-memory credential.Store. The zero value is ready to use:
// without overrides it behaves like a real store backed by a map.
type Store struct {
	// StoreName is what Name returns; DefaultName when empty.
	StoreName string

	// GetFunc overrides Get when set.
	GetFunc func(ctx context.Context, account string) (credential.Secret, humane.Error)

	// SetFunc overrides Set when set.
	SetFunc func(ctx context.Context, account string, secret credential.Secret) humane.Error

	// DeleteFunc overrides Delete when set.
	DeleteFunc func(ctx context.Context, account string) humane.Error

	mutex   sync.Mutex
	secrets map[string]credential.Secret
	calls   []Call
}

var _ credential.Store = (*Store)(nil)

// NewStore returns a Store that reports the given backend name.
func NewStore(name string) *Store {
	return &Store{StoreName: name}
}

// Name implements credential.Store.
func (store *Store) Name() string {
	if store.StoreName == "" {
		return DefaultName
	}

	return store.StoreName
}

// Get implements credential.Store.
func (store *Store) Get(ctx context.Context, account string) (credential.Secret, humane.Error) {
	store.record(Call{Method: "Get", Account: account})

	if store.GetFunc != nil {
		return store.GetFunc(ctx, account)
	}

	store.mutex.Lock()
	defer store.mutex.Unlock()

	secret, found := store.secrets[account]
	if !found {
		return credential.Secret{}, store.notFound(account)
	}

	return secret, nil
}

// Set implements credential.Store.
func (store *Store) Set(ctx context.Context, account string, secret credential.Secret) humane.Error {
	store.record(Call{Method: "Set", Account: account, Secret: secret})

	if store.SetFunc != nil {
		return store.SetFunc(ctx, account, secret)
	}

	store.mutex.Lock()
	defer store.mutex.Unlock()

	if store.secrets == nil {
		store.secrets = map[string]credential.Secret{}
	}

	store.secrets[account] = secret

	return nil
}

// Delete implements credential.Store.
func (store *Store) Delete(ctx context.Context, account string) humane.Error {
	store.record(Call{Method: "Delete", Account: account})

	if store.DeleteFunc != nil {
		return store.DeleteFunc(ctx, account)
	}

	store.mutex.Lock()
	defer store.mutex.Unlock()

	if _, found := store.secrets[account]; !found {
		return store.notFound(account)
	}

	delete(store.secrets, account)

	return nil
}

// Calls returns a copy of the recorded invocations in call order.
func (store *Store) Calls() []Call {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	return append([]Call(nil), store.calls...)
}

// Seed stores a secret without recording a call, to prepare a test.
func (store *Store) Seed(account string, secret credential.Secret) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	if store.secrets == nil {
		store.secrets = map[string]credential.Secret{}
	}

	store.secrets[account] = secret
}

// record appends one invocation to the call log.
func (store *Store) record(call Call) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.calls = append(store.calls, call)
}

// notFound builds the error a real store returns for a missing account.
func (store *Store) notFound(account string) humane.Error {
	return humane.Wrap(
		credential.NotFoundError{Account: account},
		"The mock credential store holds no secret for the account.",
		"Seed the mock with the account before the code under test reads it.",
	)
}
