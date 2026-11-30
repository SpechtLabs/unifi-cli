// Package credential defines where unifi-cli keeps the secrets of an
// account: the Site Manager or controller API key and, for the experimental
// UI account sign-in, the session cookie.
//
//	interface.go  the Store interface and the Secret it stores
//	errors.go     the typed failures callers match on
//	keyring/      the OS keychain (macOS Keychain, Secret Service, Windows Credential Manager)
//	file/         a YAML file with 0600 permissions, for headless Linux and CI
//	env/          read-only: the UNIFI_API_KEY environment variable
//	chain/        tries several stores in order
//	mocks/        a hand-written in-memory mock for tests
package credential

import (
	"context"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// Secret is everything unifi-cli stores for one account. A store keeps it as
// a single entry.
type Secret struct {
	// APIKey is the API key that authenticates calls to the Site Manager
	// API or to a controller.
	APIKey string `json:"apiKey,omitempty" yaml:"apiKey,omitempty"`

	// Cookie is the session cookie of a UI account sign-in. It is empty for
	// accounts that only use an API key.
	Cookie string `json:"cookie,omitempty" yaml:"cookie,omitempty"`

	// UpdatedAt is when the secret was stored. The chain of stores stamps it
	// on every write and uses it to tell a current secret from a stale copy
	// in another store. It is zero for secrets written by versions that did
	// not stamp them and for secrets that were never stored, such as the
	// one from the environment.
	UpdatedAt time.Time `json:"updatedAt,omitzero" yaml:"updatedAt,omitempty"`
}

// Empty reports whether the secret holds neither an API key nor a cookie.
func (secret Secret) Empty() bool {
	return secret.APIKey == "" && secret.Cookie == ""
}

// Store keeps the secrets of accounts. An account is the name of a
// unifi-cli context.
//
// Failures that callers react to carry a typed cause from this package:
// NotFoundError, ReadOnlyError and UnavailableError. Detect them with
// errors.As.
type Store interface {
	// Name returns the short name of the backend, for example "keyring",
	// "file" or "env". It is what UNIFI_CREDENTIAL_STORE accepts and
	// what messages show to the user.
	Name() string

	// Get returns the secret of an account. It fails with a cause of
	// NotFoundError when the store holds none.
	Get(ctx context.Context, account string) (Secret, humane.Error)

	// Set stores the secret of an account, replacing any previous one.
	Set(ctx context.Context, account string, secret Secret) humane.Error

	// Delete removes the secret of an account. It fails with a cause of
	// NotFoundError when the store holds none.
	Delete(ctx context.Context, account string) humane.Error
}
