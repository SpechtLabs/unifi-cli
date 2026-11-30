// Package sso defines the client for signing in to a UI account
// (sso.ui.com) with e-mail, password and a second factor.
//
// Ubiquiti does not document this API. The sign-in flow is experimental and
// exists to bootstrap a Site Manager API key without visiting the browser.
//
//	interface.go  the Client interface
//	sso/          the real client
//	mocks/        a hand-written mock for tests
package sso

import (
	"context"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// Credentials is what a user types to sign in.
type Credentials struct {
	// Username is the UI account's e-mail address or username.
	Username string

	// Password is the account password.
	Password string

	// OneTimeCode is the current code of the authenticator app. Empty on the
	// first attempt; Login returns an MFARequiredError when one is needed.
	OneTimeCode string
}

// Session is a signed-in UI account.
type Session struct {
	// AccountID is the UI account's identifier.
	AccountID string `json:"accountId"`

	// Email is the account's e-mail address.
	Email string `json:"email"`

	// Name is the account holder's display name.
	Name string `json:"name"`

	// Cookie is the session cookie that authenticates follow-up calls.
	Cookie string `json:"-"`
}

// KeyExpiration is how long a created Site Manager API key stays valid.
type KeyExpiration string

// The lifetimes the UI account service offers for an API key.
const (
	KeyExpiresInOneMonth    KeyExpiration = "1m"
	KeyExpiresInThreeMonths KeyExpiration = "3m"
	KeyExpiresInSixMonths   KeyExpiration = "6m"
	KeyExpiresInOneYear     KeyExpiration = "1y"
	KeyExpiresInThreeYears  KeyExpiration = "3y"
	KeyExpiresNever         KeyExpiration = "never"
)

// The defaults CreateAPIKey fills into the zero values of an APIKeyRequest.
const (
	// DefaultKeyName is the label of a key created without a name.
	DefaultKeyName = "unifi-cli"

	// DefaultKeyExpiration is the lifetime of a key created without one.
	DefaultKeyExpiration = KeyExpiresInOneYear

	// AllHosts is the host identifier that grants a key every console.
	AllHosts = "all"
)

// KeyExpirations lists the valid lifetimes, shortest first.
func KeyExpirations() []KeyExpiration {
	return []KeyExpiration{
		KeyExpiresInOneMonth, KeyExpiresInThreeMonths, KeyExpiresInSixMonths,
		KeyExpiresInOneYear, KeyExpiresInThreeYears, KeyExpiresNever,
	}
}

// DefaultKeyApplications lists the applications a key reaches when a
// request names none: the ones a key created in the web app carries.
func DefaultKeyApplications() []string {
	return []string{"fabric", "network", "protect"}
}

// APIKeyRequest describes the Site Manager API key to create. The zero
// value asks for a key named "unifi-cli" that is valid for one year and
// reaches the default applications on every console.
type APIKeyRequest struct {
	// Name is the key's label in the UI account, at least two characters.
	// Empty means DefaultKeyName.
	Name string

	// Expiration is how long the key stays valid. Empty means
	// DefaultKeyExpiration.
	Expiration KeyExpiration

	// Applications names the applications the key reaches through the cloud
	// connector, such as "network". Empty means DefaultKeyApplications.
	Applications []string

	// HostIDs limits the key to consoles. Empty means every console.
	HostIDs []string
}

// APIKey is a Site Manager API key created for a session.
type APIKey struct {
	// ID identifies the key in the UI account, for deleting it later.
	ID string

	// Name is the key's label in the UI account.
	Name string

	// Key is the secret key value. The service shows it only once.
	Key string

	// ExpiresAt is when the key stops working; zero when it never expires.
	ExpiresAt time.Time
}

// APIKeyInfo describes an existing Site Manager API key of a UI account.
// The secret of an existing key cannot be read back.
type APIKeyInfo struct {
	// ID identifies the key in the UI account, for deleting it.
	ID string

	// Name is the key's label in the UI account. Names are not unique.
	Name string

	// CreatedAt is when the key was created; zero when unknown.
	CreatedAt time.Time

	// ExpiresAt is when the key stops working; zero when it never expires.
	ExpiresAt time.Time

	// LastUsedAt is when the key was last used; zero when it never was.
	LastUsedAt time.Time
}

// MFARequiredError reports that the account needs a one-time code: none was
// supplied, or the supplied one was rejected.
type MFARequiredError struct {
	// Rejected reports that a one-time code was supplied and not accepted,
	// as opposed to none being supplied.
	Rejected bool
}

// Error implements error. The text never contradicts the message of the
// error it is the cause of: a rejected code is not reported as a missing
// one.
func (mfaRequired MFARequiredError) Error() string {
	if mfaRequired.Rejected {
		return "The sign-in service did not accept the code and asks for the current one."
	}

	return "The account is protected by two-factor authentication."
}

// Client signs in to a UI account.
type Client interface {
	// Login signs in. It fails with a cause of MFARequiredError when the
	// account has two-factor authentication and no code was supplied, or
	// the supplied code was rejected (MFARequiredError.Rejected).
	Login(ctx context.Context, credentials Credentials) (Session, humane.Error)

	// CreateAPIKey creates a Site Manager API key for the session, so that
	// every later call uses the official API.
	CreateAPIKey(ctx context.Context, session Session, request APIKeyRequest) (APIKey, humane.Error)

	// ListAPIKeys lists the Site Manager API keys of the session's UI
	// account, so that a caller can reuse or replace a key with the name it
	// is about to create instead of piling up identically named keys.
	ListAPIKeys(ctx context.Context, session Session) ([]APIKeyInfo, humane.Error)

	// DeleteAPIKey deletes the Site Manager API key with the given
	// identifier from the session's UI account.
	DeleteAPIKey(ctx context.Context, session Session, id string) humane.Error
}
