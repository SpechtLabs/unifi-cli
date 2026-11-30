package cloud_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager/sitemanager"
	ssoapi "github.com/spechtlabs/unifi-cli/pkg/client/sso"
	"github.com/spechtlabs/unifi-cli/pkg/client/sso/sso"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller/cloud"
)

// fixedClock is the instant every test server believes it is.
func fixedClock() time.Time {
	return time.Date(2026, time.March, 14, 15, 7, 30, 0, time.UTC)
}

// networkStub stands in for the UniFi Network controller behind the
// connector and echoes what it was asked.
func networkStub() http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = io.WriteString(writer, request.Method+" "+request.URL.RequestURI())
	})
}

// start serves a fake cloud below the given mount prefix.
func start(t *testing.T, prefix string, options ...cloud.Option) string {
	t.Helper()

	options = append([]cloud.Option{cloud.WithClock(fixedClock)}, options...)
	handler := http.Handler(cloud.New(networkStub(), options...))

	if prefix != "" {
		mux := http.NewServeMux()
		mux.Handle(prefix+"/", http.StripPrefix(prefix, handler))
		handler = mux
	}

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return server.URL + prefix
}

func TestConsoles(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		prefix   string
		pageSize int
	}{
		{name: "one page at the root", pageSize: 100},
		{name: "paginated below a prefix", prefix: "/cloud", pageSize: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			baseURL := start(t, tc.prefix)
			client := sitemanager.New(cloud.DefaultAPIKey, sitemanager.WithBaseURL(baseURL), sitemanager.WithPageSize(tc.pageSize))

			consoles, err := client.Consoles(context.Background())
			if err != nil {
				t.Fatalf("Consoles() error = %v", err)
			}

			if len(consoles) != 2 {
				t.Fatalf("len(consoles) = %d, want 2", len(consoles))
			}

			home, lake := consoles[0], consoles[1]
			if home.ID != cloud.ConsoleHomeID || home.Name != "Dream Machine Pro Max" || !home.Online || !home.Owner || home.Model != "UDM Pro Max" {
				t.Errorf("home = %+v", home)
			}

			if lake.ID != cloud.ConsoleLakeID || lake.Name != "Lake House Gateway" || !lake.Online || lake.Owner {
				t.Errorf("lake = %+v", lake)
			}

			if want := time.Date(2026, time.March, 11, 15, 0, 0, 0, time.UTC); !home.LastSeen.Equal(want) {
				t.Errorf("LastSeen = %v, want %v", home.LastSeen, want)
			}
		})
	}
}

func TestISPMetrics(t *testing.T) {
	t.Parallel()

	client := sitemanager.New("custom-key", sitemanager.WithBaseURL(start(t, "", cloud.WithAPIKey("custom-key"))))

	first, err := client.ISPMetrics(context.Background())
	if err != nil {
		t.Fatalf("ISPMetrics() error = %v", err)
	}

	second, _ := client.ISPMetrics(context.Background())

	if len(first) != 2 || first[0].ConsoleID != cloud.ConsoleHomeID || first[1].ConsoleID != cloud.ConsoleLakeID || first[0].SiteID != cloud.DemoSiteID {
		t.Fatalf("metrics = %d entries", len(first))
	}

	download := first[0].Download
	if len(download) != 288 {
		t.Fatalf("len(download) = %d, want 288", len(download))
	}

	if want := time.Date(2026, time.March, 14, 15, 5, 0, 0, time.UTC); !download[287].Time.Equal(want) {
		t.Errorf("last sample at %v, want %v", download[287].Time, want)
	}

	if want := time.Date(2026, time.March, 13, 15, 10, 0, 0, time.UTC); !download[0].Time.Equal(want) {
		t.Errorf("first sample at %v, want %v", download[0].Time, want)
	}

	for index, point := range download {
		if point.Value < 700_000_000 || point.Value > 1_000_000_000 {
			t.Fatalf("download[%d] = %v, outside the plausible range", index, point.Value)
		}

		if second[0].Download[index] != point {
			t.Fatalf("download[%d] is not deterministic", index)
		}
	}
}

func TestAuthentication(t *testing.T) {
	t.Parallel()

	baseURL := start(t, "")

	cases := []struct {
		name   string
		method string
		path   string
		header string
		cookie string
		want   int
	}{
		{name: "no credentials", method: http.MethodGet, path: "/v1/hosts", want: http.StatusUnauthorized},
		{name: "wrong key", method: http.MethodGet, path: "/v1/hosts", header: "nope", want: http.StatusUnauthorized},
		{name: "wrong key beats valid cookie", method: http.MethodGet, path: "/v1/hosts", header: "nope", cookie: cloud.SessionToken(cloud.DefaultAPIKey), want: http.StatusUnauthorized},
		{name: "valid key", method: http.MethodGet, path: "/v1/hosts", header: cloud.DefaultAPIKey, want: http.StatusOK},
		{name: "valid cookie", method: http.MethodGet, path: "/ea/isp-metrics/5m", cookie: cloud.SessionToken(cloud.DefaultAPIKey), want: http.StatusOK},
		{name: "wrong cookie", method: http.MethodGet, path: "/ea/isp-metrics/5m", cookie: "stale", want: http.StatusUnauthorized},
		{name: "connector without credentials", method: http.MethodGet, path: "/v1/connector/consoles/" + cloud.ConsoleHomeID + "/proxy/network/x", want: http.StatusUnauthorized},
		{name: "key creation without credentials", method: http.MethodPost, path: "/v1/keys", want: http.StatusUnauthorized},
		{name: "key listing with an api key only", method: http.MethodGet, path: "/v1/keys", header: cloud.DefaultAPIKey, want: http.StatusUnauthorized},
		{name: "key listing with the session", method: http.MethodGet, path: "/v1/keys", cookie: cloud.SessionToken(cloud.DefaultAPIKey), want: http.StatusOK},
		{name: "key deletion with a stale session", method: http.MethodDelete, path: "/v1/keys/demo-key-1", cookie: "stale", want: http.StatusUnauthorized},
		{name: "old key route is gone", method: http.MethodPost, path: "/v1/api-keys", cookie: cloud.SessionToken(cloud.DefaultAPIKey), want: http.StatusNotFound},
		{name: "unknown path", method: http.MethodGet, path: "/v1/unknown", header: cloud.DefaultAPIKey, want: http.StatusNotFound},
		{name: "wrong method", method: http.MethodDelete, path: "/v1/hosts", header: cloud.DefaultAPIKey, want: http.StatusNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			request, _ := http.NewRequestWithContext(context.Background(), tc.method, baseURL+tc.path, http.NoBody)
			if tc.header != "" {
				request.Header.Set("X-API-KEY", tc.header)
			}

			if tc.cookie != "" {
				request.AddCookie(&http.Cookie{Name: cloud.SessionCookieName, Value: tc.cookie})
			}

			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatalf("request failed: %v", err)
			}

			defer func() { _ = response.Body.Close() }()

			if response.StatusCode != tc.want {
				t.Errorf("status = %d, want %d", response.StatusCode, tc.want)
			}
		})
	}
}

func TestConnector(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		prefix     string
		consoleID  string
		method     string
		suffix     string
		wantStatus int
		wantBody   string
	}{
		{name: "forwards a get", consoleID: cloud.ConsoleHomeID, method: http.MethodGet, suffix: "/integration/v1/sites?limit=5", wantStatus: 200, wantBody: "GET /proxy/network/integration/v1/sites?limit=5"},
		{name: "forwards a post below a prefix", prefix: "/cloud", consoleID: cloud.ConsoleLakeID, method: http.MethodPost, suffix: "/api/s/default/cmd/devmgr", wantStatus: 200, wantBody: "POST /proxy/network/api/s/default/cmd/devmgr"},
		{name: "forwards the bare application root", consoleID: cloud.ConsoleHomeID, method: http.MethodGet, suffix: "", wantStatus: 200, wantBody: "GET /proxy/network"},
		{name: "unknown console", consoleID: "nope", method: http.MethodGet, suffix: "/integration/v1/sites", wantStatus: 404, wantBody: "console does not exist"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client := sitemanager.New(cloud.DefaultAPIKey, sitemanager.WithBaseURL(start(t, tc.prefix)))

			request, _ := http.NewRequestWithContext(context.Background(), tc.method, client.ConnectorURL(tc.consoleID)+tc.suffix, http.NoBody)
			request.Header.Set("X-API-KEY", cloud.DefaultAPIKey)

			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatalf("request failed: %v", err)
			}

			defer func() { _ = response.Body.Close() }()

			body, _ := io.ReadAll(response.Body)
			if response.StatusCode != tc.wantStatus || !strings.Contains(string(body), tc.wantBody) {
				t.Errorf("got %d %q, want %d containing %q", response.StatusCode, body, tc.wantStatus, tc.wantBody)
			}
		})
	}
}

func TestSignIn(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		credentials ssoapi.Credentials
		wantMFA     bool
		wantMessage string
	}{
		{name: "password only asks for a code", credentials: ssoapi.Credentials{Username: cloud.DemoUsername, Password: cloud.DemoPassword}, wantMFA: true, wantMessage: "requires a one-time code"},
		{name: "wrong code", credentials: ssoapi.Credentials{Username: cloud.DemoUsername, Password: cloud.DemoPassword, OneTimeCode: "000000"}, wantMFA: true, wantMessage: "not accepted"},
		{name: "wrong password", credentials: ssoapi.Credentials{Username: cloud.DemoUsername, Password: "wrong", OneTimeCode: cloud.DemoOneTimeCode}, wantMessage: "rejected the e-mail address or the password"},
		{name: "unknown user", credentials: ssoapi.Credentials{Username: "nobody@example.com", Password: cloud.DemoPassword}, wantMessage: "rejected the e-mail address or the password"},
		{name: "full sign-in", credentials: ssoapi.Credentials{Username: cloud.DemoUsername, Password: cloud.DemoPassword, OneTimeCode: cloud.DemoOneTimeCode}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			baseURL := start(t, "/cloud", cloud.WithAPIKey("handed-out-key"))
			client := sso.New(sso.WithBaseURL(baseURL), sso.WithAPIBaseURL(baseURL))

			session, err := client.Login(context.Background(), tc.credentials)
			if tc.wantMessage != "" {
				if err == nil || !strings.Contains(err.Display(), tc.wantMessage) || errors.As(err, &ssoapi.MFARequiredError{}) != tc.wantMFA {
					t.Fatalf("Login() error = %v, want %q (MFA %v)", err, tc.wantMessage, tc.wantMFA)
				}

				return
			}

			want := ssoapi.Session{AccountID: cloud.DemoAccountID, Email: cloud.DemoUsername, Name: "Demo User", Cookie: cloud.SessionCookieName + "=" + cloud.SessionToken("handed-out-key")}
			if err != nil || session != want {
				t.Fatalf("Login() = %+v, %v; want %+v", session, err, want)
			}

			key, keyErr := client.CreateAPIKey(context.Background(), session, ssoapi.APIKeyRequest{Name: "unifi-cli (laptop)", Expiration: ssoapi.KeyExpiresInThreeMonths})
			want3m := ssoapi.APIKey{ID: "demo-key-1", Name: "unifi-cli (laptop)", Key: "handed-out-key", ExpiresAt: time.Date(2026, time.June, 14, 15, 7, 30, 0, time.UTC)}
			if keyErr != nil || key != want3m {
				t.Fatalf("CreateAPIKey() = %+v, %v; want %+v", key, keyErr, want3m)
			}

			consoles, consolesErr := sitemanager.New(key.Key, sitemanager.WithBaseURL(baseURL)).Consoles(context.Background())
			if consolesErr != nil || len(consoles) != 2 {
				t.Fatalf("Consoles() with the created key = %v, %v", consoles, consolesErr)
			}
		})
	}
}

// keyCall sends a request to the key service with the demo session and
// returns the status and the decoded body.
func keyCall(t *testing.T, method string, target string, body string) (int, map[string]any) {
	t.Helper()

	request, _ := http.NewRequestWithContext(context.Background(), method, target, strings.NewReader(body))
	request.AddCookie(&http.Cookie{Name: cloud.SessionCookieName, Value: cloud.SessionToken(cloud.DefaultAPIKey)})

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}

	defer func() { _ = response.Body.Close() }()

	decoded := map[string]any{}
	_ = json.NewDecoder(response.Body).Decode(&decoded)

	return response.StatusCode, decoded
}

func TestBadRequests(t *testing.T) {
	t.Parallel()

	baseURL := start(t, "")

	cases := []struct {
		name string
		path string
		body string
	}{
		{name: "login without json", path: "/api/sso/v1/login", body: "user=demo"},
		{name: "key without json", path: "/v1/keys", body: "name=cli"},
		{name: "key with a short name", path: "/v1/keys", body: `{"name":" x ","expiration":"1y","hostIds":["all"],"appScope":["network"]}`},
		{name: "key with an unknown expiration", path: "/v1/keys", body: `{"name":"cli","expiration":"2w","hostIds":["all"],"appScope":["network"]}`},
		{name: "key without hosts", path: "/v1/keys", body: `{"name":"cli","expiration":"1y","hostIds":[],"appScope":["network"]}`},
		{name: "key without applications", path: "/v1/keys", body: `{"name":"cli","expiration":"1y","hostIds":["all"]}`},
		{name: "key with an unknown application", path: "/v1/keys", body: `{"name":"cli","expiration":"1y","hostIds":["all"],"appScope":["toaster"]}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			status, body := keyCall(t, http.MethodPost, baseURL+tc.path, tc.body)
			if status != http.StatusBadRequest || body["code"] != "bad_request" || body["traceId"] == "" {
				t.Errorf("got %d %v, want 400 bad_request", status, body)
			}
		})
	}
}

func TestKeyLifecycle(t *testing.T) {
	t.Parallel()

	baseURL := start(t, "/cloud", cloud.WithMaxAPIKeys(2))
	client := sso.New(sso.WithBaseURL(baseURL), sso.WithAPIBaseURL(baseURL))
	session := ssoapi.Session{Cookie: cloud.SessionCookieName + "=" + cloud.SessionToken(cloud.DefaultAPIKey)}

	cases := []struct {
		name       string
		expiration ssoapi.KeyExpiration
		wantID     string
		wantExpiry time.Time
		wantErr    string
	}{
		{name: "one year by default", wantID: "demo-key-1", wantExpiry: time.Date(2027, time.March, 14, 15, 7, 30, 0, time.UTC)},
		{name: "never", expiration: ssoapi.KeyExpiresNever, wantID: "demo-key-2"},
		{name: "limit reached", wantErr: "maximum number of API keys"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			key, err := client.CreateAPIKey(context.Background(), session, ssoapi.APIKeyRequest{Expiration: tc.expiration})
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Display(), tc.wantErr) {
					t.Fatalf("CreateAPIKey() error = %v, want %q", err, tc.wantErr)
				}

				return
			}

			if err != nil || key.ID != tc.wantID || key.Name != "unifi-cli" || key.Key != cloud.DefaultAPIKey || !key.ExpiresAt.Equal(tc.wantExpiry) {
				t.Fatalf("CreateAPIKey() = %+v, %v", key, err)
			}
		})
	}

	status, listed := keyCall(t, http.MethodGet, baseURL+"/v1/keys", "")
	keys, _ := listed["data"].([]any)

	if status != http.StatusOK || len(keys) != 2 {
		t.Fatalf("listing = %d with %d keys, want 200 with 2", status, len(keys))
	}

	first, _ := keys[0].(map[string]any)
	second, _ := keys[1].(map[string]any)

	if first["id"] != "demo-key-1" || first["type"] != "SITE_MANAGER" || first["maskedApiKey"] == nil || first["fullApiKey"] != nil ||
		first["expiresAt"] != "2027-03-14T15:07:30Z" || second["expiresAt"] != nil {
		t.Errorf("listing = %v", keys)
	}

	listedKeys, listErr := client.ListAPIKeys(context.Background(), session)
	if listErr != nil || len(listedKeys) != 2 || listedKeys[0].ID != "demo-key-1" || listedKeys[0].Name != "unifi-cli" ||
		!listedKeys[0].ExpiresAt.Equal(time.Date(2027, time.March, 14, 15, 7, 30, 0, time.UTC)) || !listedKeys[1].ExpiresAt.IsZero() ||
		!listedKeys[0].CreatedAt.Equal(time.Date(2026, time.March, 14, 15, 7, 30, 0, time.UTC)) {
		t.Fatalf("ListAPIKeys() = %+v, %v", listedKeys, listErr)
	}

	if err := client.DeleteAPIKey(context.Background(), session, "demo-key-1"); err != nil {
		t.Fatalf("DeleteAPIKey() error = %v", err)
	}

	if err := client.DeleteAPIKey(context.Background(), session, "demo-key-1"); err == nil || !strings.Contains(err.Display(), "refused to delete") {
		t.Fatalf("second DeleteAPIKey() error = %v, want a refusal", err)
	}

	if _, err := client.CreateAPIKey(context.Background(), session, ssoapi.APIKeyRequest{}); err != nil {
		t.Fatalf("CreateAPIKey() after freeing a slot: %v", err)
	}
}

func TestNilNetworkHandler(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/v1/connector/consoles/"+cloud.ConsoleHomeID+"/proxy/network/x", http.NoBody)
	request.Header.Set("X-API-KEY", cloud.DefaultAPIKey)

	cloud.New(nil, nil).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", recorder.Code)
	}
}

func TestSessionIsBoundToTheAPIKey(t *testing.T) {
	t.Parallel()

	baseURL := start(t, "", cloud.WithAPIKey("private-key"))

	cases := []struct {
		name   string
		cookie string
		want   int
	}{
		{name: "the constant of earlier versions", cookie: "demo-session", want: http.StatusUnauthorized},
		{name: "the session of the default key", cookie: cloud.SessionToken(cloud.DefaultAPIKey), want: http.StatusUnauthorized},
		{name: "the key itself", cookie: "private-key", want: http.StatusUnauthorized},
		{name: "empty", cookie: "", want: http.StatusUnauthorized},
		{name: "the session of the configured key", cookie: cloud.SessionToken("private-key"), want: http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			for _, path := range []string{"/v1/keys", "/v1/hosts"} {
				request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, baseURL+path, http.NoBody)
				request.AddCookie(&http.Cookie{Name: cloud.SessionCookieName, Value: tc.cookie})

				response, err := http.DefaultClient.Do(request)
				if err != nil {
					t.Fatalf("request failed: %v", err)
				}

				_ = response.Body.Close()

				if response.StatusCode != tc.want {
					t.Errorf("GET %s = %d, want %d", path, response.StatusCode, tc.want)
				}
			}
		})
	}

	if token := cloud.SessionToken("private-key"); len(token) != 64 || token == cloud.SessionToken("other-key") || strings.Contains(token, "private-key") {
		t.Errorf("SessionToken() = %q", token)
	}
}
