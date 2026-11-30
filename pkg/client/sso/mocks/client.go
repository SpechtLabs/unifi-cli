// Package mocks holds the hand-written mock of sso.Client.
package mocks

import (
	"context"
	"sync"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/client/sso"
)

// The defaults the mock answers with.
const (
	// DefaultAccountID is the account identifier of the default session.
	DefaultAccountID = "mock-account"

	// DefaultName is the display name of the default session.
	DefaultName = "Mock User"

	// DefaultCookie is the cookie of the default session.
	DefaultCookie = "UBIC_AUTH=mock-session"

	// DefaultKeyID is the identifier of the key CreateAPIKey returns by
	// default.
	DefaultKeyID = "mock-key"

	// DefaultAPIKey is the key CreateAPIKey returns by default.
	DefaultAPIKey = "mock-api-key"
)

// The names recorded in Call.Method.
const (
	MethodLogin        = "Login"
	MethodCreateAPIKey = "CreateAPIKey"
	MethodDeleteAPIKey = "DeleteAPIKey"
	MethodListAPIKeys  = "ListAPIKeys"
)

var _ sso.Client = (*Client)(nil)

// Call is one recorded invocation of the mock.
type Call struct {
	// Method is the name of the invoked method.
	Method string

	// Credentials is the argument of Login.
	Credentials sso.Credentials

	// Session is the session argument of CreateAPIKey and DeleteAPIKey.
	Session sso.Session

	// Request is the request argument of CreateAPIKey.
	Request sso.APIKeyRequest

	// KeyID is the identifier argument of DeleteAPIKey.
	KeyID string
}

// Client is an sso.Client for tests. The zero value works: Login accepts any
// credentials and CreateAPIKey returns DefaultAPIKey unless a Func field is
// set. It is safe for concurrent use.
type Client struct {
	// LoginFunc overrides Login.
	LoginFunc func(ctx context.Context, credentials sso.Credentials) (sso.Session, humane.Error)

	// CreateAPIKeyFunc overrides CreateAPIKey.
	CreateAPIKeyFunc func(ctx context.Context, session sso.Session, request sso.APIKeyRequest) (sso.APIKey, humane.Error)

	// ListAPIKeysFunc overrides ListAPIKeys.
	ListAPIKeysFunc func(ctx context.Context, session sso.Session) ([]sso.APIKeyInfo, humane.Error)

	// DeleteAPIKeyFunc overrides DeleteAPIKey.
	DeleteAPIKeyFunc func(ctx context.Context, session sso.Session, id string) humane.Error

	mutex sync.Mutex
	calls []Call
}

// NewClient returns a mock with default behavior.
func NewClient() *Client {
	return &Client{}
}

// Login records the call and answers with LoginFunc or a default session
// for the given username.
func (client *Client) Login(ctx context.Context, credentials sso.Credentials) (sso.Session, humane.Error) {
	client.record(Call{Method: MethodLogin, Credentials: credentials})

	if client.LoginFunc != nil {
		return client.LoginFunc(ctx, credentials)
	}

	return sso.Session{
		AccountID: DefaultAccountID,
		Email:     credentials.Username,
		Name:      DefaultName,
		Cookie:    DefaultCookie,
	}, nil
}

// CreateAPIKey records the call and answers with CreateAPIKeyFunc or a key
// named as requested with the secret DefaultAPIKey that never expires.
func (client *Client) CreateAPIKey(ctx context.Context, session sso.Session, request sso.APIKeyRequest) (sso.APIKey, humane.Error) {
	client.record(Call{Method: MethodCreateAPIKey, Session: session, Request: request})

	if client.CreateAPIKeyFunc != nil {
		return client.CreateAPIKeyFunc(ctx, session, request)
	}

	name := request.Name
	if name == "" {
		name = sso.DefaultKeyName
	}

	return sso.APIKey{ID: DefaultKeyID, Name: name, Key: DefaultAPIKey}, nil
}

// ListAPIKeys records the call and answers with ListAPIKeysFunc or an
// account without keys.
func (client *Client) ListAPIKeys(ctx context.Context, session sso.Session) ([]sso.APIKeyInfo, humane.Error) {
	client.record(Call{Method: MethodListAPIKeys, Session: session})

	if client.ListAPIKeysFunc != nil {
		return client.ListAPIKeysFunc(ctx, session)
	}

	return []sso.APIKeyInfo{}, nil
}

// DeleteAPIKey records the call and answers with DeleteAPIKeyFunc or nil.
func (client *Client) DeleteAPIKey(ctx context.Context, session sso.Session, id string) humane.Error {
	client.record(Call{Method: MethodDeleteAPIKey, Session: session, KeyID: id})

	if client.DeleteAPIKeyFunc != nil {
		return client.DeleteAPIKeyFunc(ctx, session, id)
	}

	return nil
}

// Calls returns a copy of the recorded calls in order.
func (client *Client) Calls() []Call {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	return append([]Call(nil), client.calls...)
}

// record appends a call.
func (client *Client) record(call Call) {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	client.calls = append(client.calls, call)
}
