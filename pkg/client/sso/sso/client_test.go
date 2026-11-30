package sso_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	root "github.com/spechtlabs/unifi-cli/pkg/client/sso"
	"github.com/spechtlabs/unifi-cli/pkg/client/sso/sso"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

const (
	testPassword = "s3cret-password"
	testCode     = "654321"
	testCookie   = "UBIC_AUTH=session-value"
	testAPIKey   = "created-api-key"
)

// response describes what the fake service answers.
type response struct {
	status     int
	body       string
	cookies    []*http.Cookie
	retryAfter string
}

// serve starts a server that records the last request and answers with the
// given response.
func serve(t *testing.T, answer response, seen *http.Request, seenBody *map[string]any) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		*seen = *request.Clone(context.Background())
		_ = json.NewDecoder(request.Body).Decode(seenBody)

		for _, cookie := range answer.cookies {
			http.SetCookie(writer, cookie)
		}

		if answer.retryAfter != "" {
			writer.Header().Set("Retry-After", answer.retryAfter)
		}

		writer.WriteHeader(answer.status)
		_, _ = writer.Write([]byte(answer.body))
	}))
	t.Cleanup(server.Close)

	return server
}

func TestLogin(t *testing.T) {
	t.Parallel()

	session := []*http.Cookie{{Name: "UBIC_AUTH", Value: "session-value"}}

	cases := []struct {
		name        string
		answer      response
		code        string
		wantSession root.Session
		wantMFA     bool
		wantMessage string
		wantAdvice  string
	}{
		{
			name:        "success with top-level account",
			answer:      response{status: 200, body: `{"uuid":"acc-1","email":"a@example.com","first_name":"Ada","last_name":"Lovelace"}`, cookies: session},
			wantSession: root.Session{AccountID: "acc-1", Email: "a@example.com", Name: "Ada Lovelace", Cookie: testCookie},
		},
		{
			name:        "success with nested account and several cookies",
			answer:      response{status: 200, body: `{"user":{"id":"acc-2","email":"b@example.com","username":"bee"}}`, cookies: []*http.Cookie{{Name: "UBIC_AUTH", Value: "session-value"}, {Name: "other", Value: "x"}}},
			wantSession: root.Session{AccountID: "acc-2", Email: "b@example.com", Name: "bee", Cookie: testCookie + "; other=x"},
		},
		{
			name:        "success with unreadable account",
			answer:      response{status: 200, body: `not json`, cookies: session},
			wantSession: root.Session{Cookie: testCookie},
		},
		{
			name:        "success with data envelope and only an e-mail",
			answer:      response{status: 200, body: `{"data":{"email":"c@example.com"}}`, cookies: session},
			wantSession: root.Session{Email: "c@example.com", Name: "c@example.com", Cookie: testCookie},
		},
		{name: "success without cookie", answer: response{status: 200, body: `{"uuid":"acc-1"}`}, wantMessage: "no session cookie", wantAdvice: "unifi login --api-key"},
		{name: "mfa by status 499", answer: response{status: 499, body: ``}, wantMFA: true, wantMessage: "requires a one-time code", wantAdvice: "authenticator app"},
		{name: "mfa by required field", answer: response{status: 401, body: `{"required":"2fa"}`}, wantMFA: true, wantMessage: "requires a one-time code", wantAdvice: "authenticator app"},
		{name: "mfa by error code", answer: response{status: 403, body: `{"code":"MFA_REQUIRED"}`}, wantMFA: true, wantMessage: "requires a one-time code", wantAdvice: "authenticator app"},
		{name: "mfa code rejected", answer: response{status: 401, body: `{"message":"Invalid 2FA token"}`}, code: testCode, wantMFA: true, wantMessage: "one-time code was not accepted", wantAdvice: "expire"},
		{name: "wrong password", answer: response{status: 401, body: `{"code":"AUTHENTICATION_FAILED","message":"Invalid username or password."}`}, wantMessage: "rejected the e-mail address or the password", wantAdvice: "unifi login --api-key"},
		{name: "forbidden", answer: response{status: 403, body: `nope`}, wantMessage: "rejected the e-mail address or the password", wantAdvice: "locked"},
		{name: "rate limited", answer: response{status: 429, retryAfter: "90"}, wantMessage: "rate limiting", wantAdvice: "Wait 1m30s"},
		{name: "rate limited without header", answer: response{status: 429}, wantMessage: "rate limiting", wantAdvice: "Wait a few minutes"},
		{name: "server error is not mfa", answer: response{status: 500, body: `{"message":"mfa backend down"}`}, wantMessage: "having trouble", wantAdvice: "status.ui.com"},
		{name: "unexpected status", answer: response{status: 400, body: `{"message":"bad"}`}, wantMessage: "refused the sign-in request", wantAdvice: "update unifi-cli"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			seen := http.Request{}
			seenBody := map[string]any{}
			logs := &bytes.Buffer{}
			server := serve(t, tc.answer, &seen, &seenBody)
			client := sso.New(sso.WithBaseURL(server.URL), sso.WithUserAgent("agent/1"), sso.WithHTTPClient(server.Client()),
				sso.WithLogger(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))))

			got, err := client.Login(context.Background(), root.Credentials{Username: "user@example.com", Password: testPassword, OneTimeCode: tc.code})

			if seen.Method != http.MethodPost || seen.URL.Path != "/api/sso/v1/login" || seen.Header.Get("User-Agent") != "agent/1" {
				t.Errorf("request = %s %s", seen.Method, seen.URL.Path)
			}

			if seenBody["user"] != "user@example.com" || seenBody["password"] != testPassword || seenBody["token"] != tc.code || seenBody["rememberMe"] != true {
				t.Errorf("request body has unexpected fields")
			}

			for _, secret := range []string{testPassword, testCode, "session-value"} {
				if strings.Contains(logs.String(), secret) {
					t.Errorf("log leaks a secret: %s", logs.String())
				}
			}

			if tc.wantMessage == "" {
				if err != nil || got != tc.wantSession {
					t.Fatalf("Login() = %+v, %v; want %+v", got, err, tc.wantSession)
				}

				return
			}

			if err == nil {
				t.Fatal("Login() error = nil")
			}

			if errors.As(err, &root.MFARequiredError{}) != tc.wantMFA {
				t.Errorf("cause is MFARequiredError = %v, want %v", !tc.wantMFA, tc.wantMFA)
			}

			display := err.Display()
			if !strings.Contains(display, tc.wantMessage) || !strings.Contains(display, tc.wantAdvice) {
				t.Errorf("Display() = %q, want it to contain %q and %q", display, tc.wantMessage, tc.wantAdvice)
			}

			if strings.Contains(display, testPassword) || (tc.code != "" && strings.Contains(display, tc.code)) {
				t.Errorf("Display() leaks a secret: %q", display)
			}
		})
	}
}

func TestLoginWithoutServer(t *testing.T) {
	t.Parallel()

	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()

	secure := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(secure.Close)

	valid := root.Credentials{Username: "user@example.com", Password: testPassword}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()

	cases := []struct {
		name        string
		ctx         context.Context
		client      *sso.Client
		credentials root.Credentials
		wantMessage string
		wantAdvice  string
	}{
		{name: "missing password", ctx: context.Background(), client: sso.New(sso.WithBaseURL(closed.URL)), credentials: root.Credentials{Username: "user@example.com"}, wantMessage: "both required", wantAdvice: "unifi login"},
		{name: "missing username", ctx: context.Background(), client: sso.New(sso.WithBaseURL(closed.URL)), credentials: root.Credentials{Password: testPassword}, wantMessage: "both required", wantAdvice: "unifi login"},
		{name: "connection refused", ctx: context.Background(), client: sso.New(sso.WithBaseURL(closed.URL)), credentials: valid, wantMessage: "could not be reached", wantAdvice: "internet connection"},
		{name: "untrusted certificate", ctx: context.Background(), client: sso.New(sso.WithBaseURL(secure.URL)), credentials: valid, wantMessage: "TLS certificate", wantAdvice: "proxy"},
		{name: "invalid url", ctx: context.Background(), client: sso.New(sso.WithBaseURL("http://bad host")), credentials: valid, wantMessage: "not a valid URL", wantAdvice: "SSO and cloud URLs"},
		{name: "canceled", ctx: canceled, client: sso.New(sso.WithBaseURL(secure.URL)), credentials: valid, wantMessage: "canceled", wantAdvice: "again"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := tc.client.Login(tc.ctx, tc.credentials)
			if err == nil {
				t.Fatal("Login() error = nil")
			}

			display := err.Display()
			if !strings.Contains(display, tc.wantMessage) || !strings.Contains(display, tc.wantAdvice) {
				t.Errorf("Display() = %q, want it to contain %q and %q", display, tc.wantMessage, tc.wantAdvice)
			}

			if strings.Contains(display, testPassword) {
				t.Errorf("Display() leaks the password: %q", display)
			}
		})
	}
}

// manualSteps is the advice every key failure has to end with.
const manualSteps = "Create the key by hand: open https://unifi.ui.com → Settings → API Keys (Control Plane → Integrations), create a key, then run `unifi login --api-key`."

// endsWithManualSteps reports whether the manual steps are the last advice.
func endsWithManualSteps(advice []string) bool {
	return len(advice) > 0 && advice[len(advice)-1] == manualSteps
}

func TestCreateAPIKey(t *testing.T) {
	t.Parallel()

	const created = `{"data":{"id":"key-1","name":"laptop","type":"SITE_MANAGER","fullApiKey":"created-api-key","expiresAt":"2027-03-14T15:07:30Z"},"traceId":"t-1"}`

	defaults := map[string]any{"name": "unifi-cli", "expiration": "1y", "hostIds": []any{"all"}, "appScope": []any{"fabric", "network", "protect"}}
	expires := time.Date(2027, time.March, 14, 15, 7, 30, 0, time.UTC)

	cases := []struct {
		name        string
		answer      response
		options     []sso.Option
		request     root.APIKeyRequest
		cookie      string
		wantPath    string
		wantBody    map[string]any
		wantKey     root.APIKey
		wantMessage string
		wantAdvice  string
		wantCause   string
		noRequest   bool
	}{
		{
			name: "real contract with defaults", answer: response{status: 200, body: created}, cookie: testCookie,
			wantPath: "/v1/keys", wantBody: defaults,
			wantKey: root.APIKey{ID: "key-1", Name: "laptop", Key: testAPIKey, ExpiresAt: expires},
		},
		{
			name: "explicit request", answer: response{status: 201, body: `{"data":{"id":"key-2","fullApiKey":"created-api-key","expiresAt":null}}`}, cookie: testCookie,
			request:  root.APIKeyRequest{Name: "  unifi-cli (mac)  ", Expiration: root.KeyExpiresNever, Applications: []string{"network"}, HostIDs: []string{"host-1"}},
			wantPath: "/v1/keys", wantBody: map[string]any{"name": "unifi-cli (mac)", "expiration": "never", "hostIds": []any{"host-1"}, "appScope": []any{"network"}},
			wantKey: root.APIKey{ID: "key-2", Name: "unifi-cli (mac)", Key: testAPIKey},
		},
		{name: "older field name under data", answer: response{status: 200, body: `{"data":{"apiKey":"created-api-key"}}`}, cookie: testCookie, wantPath: "/v1/keys", wantBody: defaults, wantKey: root.APIKey{Name: "unifi-cli", Key: testAPIKey}},
		{name: "older field name at top level", answer: response{status: 200, body: `{"key":"created-api-key"}`}, cookie: testCookie, wantPath: "/v1/keys", wantBody: defaults, wantKey: root.APIKey{Name: "unifi-cli", Key: testAPIKey}},
		{name: "custom path without slash", answer: response{status: 200, body: created}, options: []sso.Option{sso.WithAPIKeyPath("custom/keys")}, cookie: testCookie, wantPath: "/custom/keys", wantBody: defaults, wantKey: root.APIKey{ID: "key-1", Name: "laptop", Key: testAPIKey, ExpiresAt: expires}},
		{name: "missing cookie", noRequest: true, wantMessage: "no cookie", wantAdvice: "unifi login --sso"},
		{name: "name too short", cookie: testCookie, request: root.APIKeyRequest{Name: " x "}, noRequest: true, wantMessage: "too short", wantAdvice: "at least two characters"},
		{name: "unknown expiration", cookie: testCookie, request: root.APIKeyRequest{Expiration: "2w"}, noRequest: true, wantMessage: `"2w" is not a lifetime`, wantAdvice: "1m, 3m, 6m, 1y, 3y, never"},
		{name: "key limit reached", answer: response{status: 403, body: `{"code":"forbidden","traceId":"t-403"}`}, cookie: testCookie, wantPath: "/v1/keys", wantBody: defaults, wantMessage: "refused to create the API key", wantAdvice: "Your UI account reached the maximum number of API keys. Delete one at https://unifi.ui.com/settings/api-keys or pass an existing key with `unifi login --api-key`.", wantCause: `code "forbidden", trace ID "t-403"`},
		{name: "session not accepted", answer: response{status: 401, body: `{"code":"unauthorized","traceId":"t-401"}`}, cookie: testCookie, wantPath: "/v1/keys", wantBody: defaults, wantMessage: "did not accept the session", wantAdvice: "Sign in again", wantCause: `trace ID "t-401"`},
		{name: "invalid data", answer: response{status: 400, body: `{"code":"bad_request","traceId":"t-400"}`}, cookie: testCookie, wantPath: "/v1/keys", wantBody: defaults, wantMessage: "refused to create the API key", wantAdvice: `bug in unifi-cli: report it at https://github.com/spechtlabs/unifi-cli/issues with the trace ID "t-400"`, wantCause: `trace ID "t-400"`},
		{name: "endpoint gone without envelope", answer: response{status: 404, body: `<html/>`}, cookie: testCookie, wantPath: "/v1/keys", wantBody: defaults, wantMessage: "refused to create the API key", wantAdvice: "no longer exists", wantCause: "HTTP status 404"},
		{name: "server error", answer: response{status: 500, body: `{"code":"server_error","traceId":"t-500"}`}, cookie: testCookie, wantPath: "/v1/keys", wantBody: defaults, wantMessage: "having trouble", wantAdvice: "Try again later", wantCause: `trace ID "t-500"`},
		{name: "bad gateway", answer: response{status: 502, body: `{"code":"bad_gateway","traceId":"t-502"}`}, cookie: testCookie, wantPath: "/v1/keys", wantBody: defaults, wantMessage: "having trouble", wantAdvice: "Try again later", wantCause: `code "bad_gateway"`},
		{name: "rate limited", answer: response{status: 429, retryAfter: "30"}, cookie: testCookie, wantPath: "/v1/keys", wantBody: defaults, wantMessage: "refused to create the API key", wantAdvice: "Wait 30s"},
		{name: "unexpected status", answer: response{status: 409, body: `{"code":"conflict","traceId":"t-409"}`}, cookie: testCookie, wantPath: "/v1/keys", wantBody: defaults, wantMessage: "refused to create the API key", wantAdvice: "may have changed", wantCause: `code "conflict"`},
		{name: "response without key", answer: response{status: 200, body: `{"data":{"name":"cli"}}`}, cookie: testCookie, wantPath: "/v1/keys", wantBody: defaults, wantMessage: "without a key", wantAdvice: "update unifi-cli"},
		{name: "response not json", answer: response{status: 200, body: `ok`}, cookie: testCookie, wantPath: "/v1/keys", wantBody: defaults, wantMessage: "without a key", wantAdvice: "update unifi-cli"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			seen := http.Request{}
			seenBody := map[string]any{}
			logs := &bytes.Buffer{}
			server := serve(t, tc.answer, &seen, &seenBody)
			options := append([]sso.Option{
				sso.WithAPIBaseURL(server.URL), sso.WithBaseURL("http://127.0.0.1:1"),
				sso.WithLogger(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))),
			}, tc.options...)

			key, err := sso.New(options...).CreateAPIKey(context.Background(), root.Session{Cookie: tc.cookie}, tc.request)

			if tc.noRequest != (seen.Method == "") {
				t.Fatalf("request sent = %v, want %v", seen.Method != "", !tc.noRequest)
			}

			if !tc.noRequest {
				if seen.Method != http.MethodPost || seen.URL.Path != tc.wantPath || !reflect.DeepEqual(seenBody, tc.wantBody) {
					t.Errorf("request = %s %s %v, want POST %s %v", seen.Method, seen.URL.Path, seenBody, tc.wantPath, tc.wantBody)
				}

				if seen.Header.Get("Cookie") != tc.cookie || seen.Header.Get("Origin") != "https://unifi.ui.com" ||
					seen.Header.Get("Referer") != "https://unifi.ui.com/" || seen.Header.Get("Content-Type") != "application/json" {
					t.Errorf("request headers = %v", seen.Header)
				}
			}

			if strings.Contains(logs.String(), "session-value") || strings.Contains(logs.String(), testAPIKey) {
				t.Errorf("log leaks a secret: %s", logs.String())
			}

			if tc.wantMessage == "" {
				if err != nil || key != tc.wantKey {
					t.Fatalf("CreateAPIKey() = %+v, %v; want %+v", key, err, tc.wantKey)
				}

				return
			}

			if err == nil {
				t.Fatal("CreateAPIKey() error = nil")
			}

			display := err.Display()
			if !strings.Contains(display, tc.wantMessage) || !strings.Contains(display, tc.wantAdvice) || !strings.Contains(display, tc.wantCause) {
				t.Errorf("Display() = %q, want %q, %q and %q", display, tc.wantMessage, tc.wantAdvice, tc.wantCause)
			}

			if seen.Method != "" && !endsWithManualSteps(err.Advice()) {
				t.Errorf("Advice() = %q, want the manual steps last", err.Advice())
			}
		})
	}
}

func TestDeleteAPIKey(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		answer      response
		cookie      string
		id          string
		wantPath    string
		wantMessage string
		wantAdvice  string
	}{
		{name: "deleted", answer: response{status: 200, body: `{"traceId":"t"}`}, cookie: testCookie, id: "key 1", wantPath: "/v1/keys/key%201"},
		{name: "no content", answer: response{status: 204}, cookie: testCookie, id: "key-1", wantPath: "/v1/keys/key-1"},
		{name: "missing cookie", id: "key-1", wantMessage: "no cookie", wantAdvice: "unifi login --sso"},
		{name: "missing id", cookie: testCookie, id: "  ", wantMessage: "none was given", wantAdvice: "by hand"},
		{name: "unknown key", answer: response{status: 404, body: `{"code":"not_found","traceId":"t-404"}`}, cookie: testCookie, id: "gone", wantPath: "/v1/keys/gone", wantMessage: "refused to delete the API key", wantAdvice: "no longer exists"},
		{name: "session not accepted", answer: response{status: 401, body: `{"code":"unauthorized","traceId":"t-401"}`}, cookie: testCookie, id: "key-1", wantPath: "/v1/keys/key-1", wantMessage: "did not accept the session", wantAdvice: `trace ID "t-401"`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			seen := http.Request{}
			seenBody := map[string]any{}
			server := serve(t, tc.answer, &seen, &seenBody)

			err := sso.New(sso.WithAPIBaseURL(server.URL)).DeleteAPIKey(context.Background(), root.Session{Cookie: tc.cookie}, tc.id)

			if tc.wantPath != "" && (seen.Method != http.MethodDelete || seen.URL.EscapedPath() != tc.wantPath ||
				seen.Header.Get("Cookie") != tc.cookie || seen.Header.Get("Origin") != "https://unifi.ui.com") {
				t.Errorf("request = %s %s", seen.Method, seen.URL.EscapedPath())
			}

			if tc.wantPath == "" && seen.Method != "" {
				t.Errorf("a request was sent: %s %s", seen.Method, seen.URL.Path)
			}

			if tc.wantMessage == "" {
				if err != nil {
					t.Fatalf("DeleteAPIKey() error = %v", err)
				}

				return
			}

			if err == nil {
				t.Fatal("DeleteAPIKey() error = nil")
			}

			if display := err.Display(); !strings.Contains(display, tc.wantMessage) || !strings.Contains(display, tc.wantAdvice) {
				t.Errorf("Display() = %q, want %q and %q", display, tc.wantMessage, tc.wantAdvice)
			}
		})
	}
}

func TestKeyNetworkFailures(t *testing.T) {
	t.Parallel()

	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()

	client := sso.New(sso.WithAPIBaseURL(closed.URL))
	_, createErr := client.CreateAPIKey(context.Background(), root.Session{Cookie: testCookie}, root.APIKeyRequest{})
	deleteErr := client.DeleteAPIKey(context.Background(), root.Session{Cookie: testCookie}, "key-1")

	cases := []struct {
		name        string
		err         humane.Error
		wantMessage string
		wantAdvice  string
	}{
		{name: "create", err: createErr, wantMessage: "could not be created automatically", wantAdvice: "Settings → API Keys"},
		{name: "delete", err: deleteErr, wantMessage: "could not be deleted", wantAdvice: "by hand"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.err == nil {
				t.Fatal("error = nil")
			}

			if display := tc.err.Display(); !strings.Contains(display, tc.wantMessage) || !strings.Contains(display, tc.wantAdvice) {
				t.Errorf("Display() = %q", display)
			}
		})
	}
}

func TestKeyDefaults(t *testing.T) {
	t.Parallel()

	if got := root.KeyExpirations(); len(got) != 6 || got[0] != root.KeyExpiresInOneMonth || got[5] != root.KeyExpiresNever {
		t.Errorf("KeyExpirations() = %v", got)
	}

	if got := root.DefaultKeyApplications(); !reflect.DeepEqual(got, []string{"fabric", "network", "protect"}) {
		t.Errorf("DefaultKeyApplications() = %v", got)
	}

	if sso.DefaultAPIBaseURL != "https://developer.svc.ui.com" || sso.DefaultAPIKeyPath != "/v1/keys" {
		t.Errorf("defaults = %s%s", sso.DefaultAPIBaseURL, sso.DefaultAPIKeyPath)
	}
}

// counted answers every request with one status and counts the requests.
func counted(t *testing.T, statuses ...int) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	seen := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(statuses[min(int(seen.Add(1)), len(statuses))-1])
		_, _ = writer.Write([]byte(`{"code":"bad_gateway","traceId":"t"}`))
	}))
	t.Cleanup(server.Close)

	return server, seen
}

func TestOnlyIdempotentCallsAreRetried(t *testing.T) {
	t.Parallel()

	session := root.Session{Cookie: testCookie}

	cases := []struct {
		name         string
		statuses     []int
		call         func(client *sso.Client) humane.Error
		wantErr      bool
		wantRequests int32
	}{
		{
			name: "sign-in is sent once on 502", statuses: []int{502, 200}, wantErr: true, wantRequests: 1,
			call: func(client *sso.Client) humane.Error {
				_, err := client.Login(context.Background(), root.Credentials{Username: "user@example.com", Password: testPassword})

				return err
			},
		},
		{
			name: "sign-in is sent once on 429", statuses: []int{429, 200}, wantErr: true, wantRequests: 1,
			call: func(client *sso.Client) humane.Error {
				_, err := client.Login(context.Background(), root.Credentials{Username: "user@example.com", Password: testPassword})

				return err
			},
		},
		{
			name: "key creation is sent once on 503", statuses: []int{503, 200}, wantErr: true, wantRequests: 1,
			call: func(client *sso.Client) humane.Error {
				_, err := client.CreateAPIKey(context.Background(), session, root.APIKeyRequest{})

				return err
			},
		},
		{
			name: "key deletion is retried on 502", statuses: []int{502, 504, 200}, wantRequests: 3,
			call: func(client *sso.Client) humane.Error {
				return client.DeleteAPIKey(context.Background(), session, "key-1")
			},
		},
		{
			name: "key deletion gives up after four attempts", statuses: []int{502}, wantErr: true, wantRequests: 4,
			call: func(client *sso.Client) humane.Error {
				return client.DeleteAPIKey(context.Background(), session, "key-1")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server, seen := counted(t, tc.statuses...)
			client := sso.New(sso.WithBaseURL(server.URL), sso.WithAPIBaseURL(server.URL), sso.WithRetryBackoff(time.Millisecond))

			err := tc.call(client)
			if (err != nil) != tc.wantErr || seen.Load() != tc.wantRequests {
				t.Errorf("error = %v after %d requests, want failure %v after %d", err, seen.Load(), tc.wantErr, tc.wantRequests)
			}
		})
	}
}

func TestSessionNeverFollowsARedirectToAnotherOrigin(t *testing.T) {
	t.Parallel()

	session := root.Session{Cookie: testCookie}

	cases := []struct {
		name       string
		httpClient *http.Client
		call       func(client *sso.Client) humane.Error
	}{
		{
			name: "sign-in",
			call: func(client *sso.Client) humane.Error {
				_, err := client.Login(context.Background(), root.Credentials{Username: "user@example.com", Password: testPassword})

				return err
			},
		},
		{
			name: "key creation with an injected HTTP client", httpClient: &http.Client{},
			call: func(client *sso.Client) humane.Error {
				_, err := client.CreateAPIKey(context.Background(), session, root.APIKeyRequest{})

				return err
			},
		},
		{
			name: "key deletion",
			call: func(client *sso.Client) humane.Error {
				return client.DeleteAPIKey(context.Background(), session, "key-1")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			elsewhere := &atomic.Int32{}
			other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere.Add(1) }))
			t.Cleanup(other.Close)

			// 307 keeps method, body and headers, the worst case for a leak.
			origin := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				http.Redirect(writer, request, other.URL+request.URL.Path, http.StatusTemporaryRedirect)
			}))
			t.Cleanup(origin.Close)

			client := sso.New(sso.WithBaseURL(origin.URL), sso.WithAPIBaseURL(origin.URL), sso.WithHTTPClient(tc.httpClient))

			err := tc.call(client)

			var redirectError *transport.RedirectError
			if err == nil || !errors.As(err, &redirectError) || redirectError.To != other.URL {
				t.Fatalf("error = %v, want a refused redirect to %s", err, other.URL)
			}

			display := err.Display()
			if !strings.Contains(display, "The UI account service redirected the request to another origin") ||
				strings.Contains(display, testPassword) || strings.Contains(display, "session-value") {
				t.Errorf("Display() = %q", display)
			}

			if elsewhere.Load() != 0 {
				t.Errorf("the other origin received %d requests", elsewhere.Load())
			}

			if tc.httpClient != nil && tc.httpClient.CheckRedirect != nil {
				t.Errorf("the injected HTTP client was changed")
			}
		})
	}
}

func TestListAPIKeys(t *testing.T) {
	t.Parallel()

	const listing = `{"data":[
		{"id":"key-1","name":"unifi-cli (laptop)","type":"SITE_MANAGER","maskedApiKey":"****","createdAt":"2026-03-14T15:07:30Z","expiresAt":"2027-03-14T15:07:30Z","lastUsedAt":"2026-04-01T08:00:00Z"},
		{"id":"key-2","name":"unifi-cli (laptop)","expiresAt":null,"lastUsedAt":null}
	],"httpStatusCode":200,"traceId":"t"}`

	cases := []struct {
		name        string
		answer      response
		cookie      string
		want        []root.APIKeyInfo
		wantMessage string
		wantAdvice  string
		noRequest   bool
	}{
		{
			name: "keys in the order of the service", answer: response{status: 200, body: listing}, cookie: testCookie,
			want: []root.APIKeyInfo{
				{ID: "key-1", Name: "unifi-cli (laptop)", CreatedAt: time.Date(2026, 3, 14, 15, 7, 30, 0, time.UTC), ExpiresAt: time.Date(2027, 3, 14, 15, 7, 30, 0, time.UTC), LastUsedAt: time.Date(2026, 4, 1, 8, 0, 0, 0, time.UTC)},
				{ID: "key-2", Name: "unifi-cli (laptop)"},
			},
		},
		{name: "no keys", answer: response{status: 200, body: `{"data":[]}`}, cookie: testCookie, want: []root.APIKeyInfo{}},
		{name: "missing cookie", noRequest: true, wantMessage: "no cookie", wantAdvice: "unifi login --sso"},
		{name: "session not accepted", answer: response{status: 401, body: `{"code":"unauthorized","traceId":"t-401"}`}, cookie: testCookie, wantMessage: "did not accept the session", wantAdvice: `trace ID "t-401"`},
		{name: "not json", answer: response{status: 200, body: `<html/>`}, cookie: testCookie, wantMessage: "does not understand", wantAdvice: "update unifi-cli"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			seen := http.Request{}
			seenBody := map[string]any{}
			server := serve(t, tc.answer, &seen, &seenBody)

			keys, err := sso.New(sso.WithAPIBaseURL(server.URL)).ListAPIKeys(context.Background(), root.Session{Cookie: tc.cookie})

			if tc.noRequest != (seen.Method == "") {
				t.Fatalf("request sent = %v, want %v", seen.Method != "", !tc.noRequest)
			}

			if !tc.noRequest && (seen.Method != http.MethodGet || seen.URL.Path != "/v1/keys" || seen.Header.Get("Cookie") != tc.cookie ||
				seen.Header.Get("Origin") != "https://unifi.ui.com") {
				t.Errorf("request = %s %s %v", seen.Method, seen.URL.Path, seen.Header)
			}

			if tc.wantMessage == "" {
				if err != nil || !reflect.DeepEqual(keys, tc.want) {
					t.Fatalf("ListAPIKeys() = %+v, %v; want %+v", keys, err, tc.want)
				}

				return
			}

			if err == nil {
				t.Fatal("ListAPIKeys() error = nil")
			}

			if display := err.Display(); !strings.Contains(display, tc.wantMessage) || !strings.Contains(display, tc.wantAdvice) {
				t.Errorf("Display() = %q, want %q and %q", display, tc.wantMessage, tc.wantAdvice)
			}
		})
	}
}

// TestOneTimeCodeErrorsSayOneThing pins that a rejected code is never also
// reported as a missing one: the message and its cause tell the same story.
func TestOneTimeCodeErrorsSayOneThing(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		code         string
		answer       response
		wantRejected bool
		want         string
		wantNot      []string
	}{
		{name: "missing code", answer: response{status: 499}, want: "requires a one-time code", wantNot: []string{"not accept"}},
		{name: "rejected code", code: testCode, answer: response{status: 401, body: `{"code":"MFA_TOKEN_INVALID"}`}, wantRejected: true, want: "The one-time code was not accepted.", wantNot: []string{"is required", "requires a one-time code"}},
		{name: "rejected code by status 499", code: testCode, answer: response{status: 499}, wantRejected: true, want: "The one-time code was not accepted.", wantNot: []string{"is required", "requires a one-time code"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			seen := http.Request{}
			seenBody := map[string]any{}
			server := serve(t, tc.answer, &seen, &seenBody)

			_, err := sso.New(sso.WithBaseURL(server.URL)).Login(context.Background(), root.Credentials{Username: "user@example.com", Password: testPassword, OneTimeCode: tc.code})

			var mfaRequired root.MFARequiredError
			if err == nil || !errors.As(err, &mfaRequired) || mfaRequired.Rejected != tc.wantRejected {
				t.Fatalf("Login() error = %v, cause %+v; want MFARequiredError{Rejected: %v}", err, mfaRequired, tc.wantRejected)
			}

			display := err.Display()
			if !strings.Contains(display, tc.want) {
				t.Errorf("Display() = %q, want it to contain %q", display, tc.want)
			}

			for _, unwanted := range tc.wantNot {
				if strings.Contains(display, unwanted) {
					t.Errorf("Display() = %q, must not contain %q", display, unwanted)
				}
			}
		})
	}
}
