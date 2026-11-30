// Package sso is the EXPERIMENTAL client for signing in to a UI account.
//
// Ubiquiti does not document this API. Everything here is derived from how
// the web sign-in behaves and is written defensively; each assumption is
// spelled out next to the code that relies on it:
//
//   - Sign-in is POST {base}/api/sso/v1/login with a JSON body of user,
//     password, token (the one-time code, empty on the first attempt) and
//     rememberMe.
//   - A successful sign-in answers 200 with the account as a JSON object and
//     sets one or more session cookies (UBIC_AUTH at the time of writing).
//   - An account with two-factor authentication answers HTTP 499, or another
//     4xx whose body mentions the second factor, until a code is supplied.
//   - API keys are managed on {apiBase}/v1/keys, the backend of the API Keys
//     page of the Site Manager web app (unifi.ui.com), authenticated only by
//     the session cookies. The contract was read from the web app and is in
//     keys.go; it has not been verified against the real service, so the
//     path is an option and every failure explains how to create a key by
//     hand.
//
// The client never logs passwords, one-time codes, cookies or keys.
package sso

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/client/sso"
)

// loginPath is the sign-in endpoint below the base URL.
const loginPath = "/api/sso/v1/login"

// The advice shared by several failures.
const (
	adviceAPIKeyLogin = "Sign in with an API key instead: run `unifi login --api-key`." //nolint:gosec // G101: advice text, not a credential
	adviceManualKey   = "Create the key by hand: open https://unifi.ui.com → Settings → API Keys (Control Plane → Integrations), create a key, then run `unifi login --api-key`."
)

var _ sso.Client = (*Client)(nil)

// Client signs in to a UI account over HTTP.
type Client struct {
	baseURL    string
	apiBaseURL string
	apiKeyPath string
	httpClient *http.Client
	logger     *slog.Logger
	userAgent  string
	clock      func() time.Time
}

// New returns a client for the production services unless options say
// otherwise.
func New(optionFunctions ...Option) *Client {
	resolved := resolveOptions(optionFunctions)

	return &Client{
		baseURL:    resolved.baseURL,
		apiBaseURL: resolved.apiBaseURL,
		apiKeyPath: resolved.apiKeyPath,
		httpClient: resolved.httpClient,
		logger:     resolved.logger,
		userAgent:  resolved.userAgent,
		clock:      resolved.clock,
	}
}

// Login signs in with a password and, when the account requires it, a
// one-time code. The returned error has a cause of sso.MFARequiredError when
// a code is missing or was rejected, so callers can prompt and retry.
func (client *Client) Login(ctx context.Context, credentials sso.Credentials) (sso.Session, humane.Error) {
	if credentials.Username == "" || credentials.Password == "" {
		return sso.Session{}, humane.New("The e-mail address and the password are both required to sign in.",
			"Run `unifi login` and enter both when prompted.", adviceAPIKeyLogin,
		)
	}

	payload := loginRequest{
		User:       credentials.Username,
		Password:   credentials.Password,
		Token:      credentials.OneTimeCode,
		RememberMe: true,
	}

	reply, sendErr := client.postJSON(ctx, client.baseURL+loginPath, "", payload)
	if sendErr != nil {
		return sso.Session{}, humane.Wrap(sendErr, "Signing in to the UI account failed.", adviceAPIKeyLogin)
	}

	if reply.status != http.StatusOK {
		return sso.Session{}, loginFailure(reply, credentials.OneTimeCode != "")
	}

	return sessionFrom(reply)
}
