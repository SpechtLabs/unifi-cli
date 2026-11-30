package transport_test

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

const testKey = "secret-test-key"

func newClient(server *httptest.Server, extra ...transport.Option) *transport.Client {
	setters := append([]transport.Option{
		transport.WithAPIKey(testKey),
		transport.WithRetryBackoff(time.Millisecond),
		transport.WithHTTPClient(server.Client()),
	}, extra...)

	return transport.New(server.URL+"/", setters...)
}

func TestDoSendsHeadersAndBody(t *testing.T) {
	t.Parallel()

	var seen *http.Request

	var seenBody map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		seen = request.Clone(context.Background())
		_ = json.NewDecoder(request.Body).Decode(&seenBody)
		_, _ = writer.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(server.Close)

	client := newClient(server,
		transport.WithUserAgent("unifi-cli/1.2.3"),
		transport.WithHeaders(map[string]string{"X-Extra": "yes"}),
		transport.WithCookie("TOKEN=abc"),
	)

	var out struct {
		OK bool `json:"ok"`
	}

	err := client.Do(t.Context(), http.MethodPost, "/things", url.Values{"limit": {"5"}}, map[string]any{"name": "x"}, &out)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}

	cases := []struct {
		name string
		got  string
		want string
	}{
		{name: "api key", got: seen.Header.Get("X-API-KEY"), want: testKey},
		{name: "user agent", got: seen.Header.Get("User-Agent"), want: "unifi-cli/1.2.3"},
		{name: "extra header", got: seen.Header.Get("X-Extra"), want: "yes"},
		{name: "cookie", got: seen.Header.Get("Cookie"), want: "TOKEN=abc"},
		{name: "content type", got: seen.Header.Get("Content-Type"), want: "application/json"},
		{name: "accept", got: seen.Header.Get("Accept"), want: "application/json"},
		{name: "path", got: seen.URL.Path, want: "/things"},
		{name: "query", got: seen.URL.RawQuery, want: "limit=5"},
		{name: "body", got: seenBody["name"].(string), want: "x"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Errorf("got %q, want %q", tc.got, tc.want)
			}
		})
	}

	if !out.OK {
		t.Errorf("response was not decoded")
	}
}

func TestDoStatusMapping(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		status      int
		body        string
		wantProblem string
		wantAdvice  string
		wantMessage string
	}{
		{name: "unauthorized", status: 401, body: `{"message":"Unauthorized"}`, wantProblem: "rejected the API key", wantAdvice: "unifi login", wantMessage: "Unauthorized"},
		{name: "forbidden", status: 403, body: `{"meta":{"rc":"error","msg":"api.err.NoPermission"}}`, wantProblem: "not allowed", wantAdvice: "write access", wantMessage: "api.err.NoPermission"},
		{name: "not found", status: 404, body: `{"error":{"message":"no route"}}`, wantProblem: "does not know", wantAdvice: "Network 9.0", wantMessage: "no route"},
		{name: "rate limited", status: 429, body: `{"error":"slow down"}`, wantProblem: "rate limiting", wantAdvice: "Wait", wantMessage: "slow down"},
		{name: "server error", status: 500, body: `<html>boom</html>`, wantProblem: "failed to handle", wantAdvice: "restarting", wantMessage: ""},
		{name: "bad request", status: 400, body: `plain text`, wantProblem: "rejected the request", wantAdvice: "Correct the values", wantMessage: "plain text"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(tc.status)
				_, _ = writer.Write([]byte(tc.body))
			}))
			t.Cleanup(server.Close)

			err := newClient(server).Do(t.Context(), http.MethodPost, "/x", nil, nil, nil)
			if err == nil {
				t.Fatal("Do() error = nil, want error")
			}

			if !strings.Contains(err.Error(), tc.wantProblem) {
				t.Errorf("problem = %q, want it to contain %q", err.Error(), tc.wantProblem)
			}

			if advice := strings.Join(err.Advice(), "\n"); !strings.Contains(advice, tc.wantAdvice) {
				t.Errorf("advice = %q, want it to contain %q", advice, tc.wantAdvice)
			}

			var statusError *transport.StatusError
			if !errors.As(err, &statusError) {
				t.Fatalf("errors.As(StatusError) = false for %v", err)
			}

			if statusError.StatusCode != tc.status || statusError.Message != tc.wantMessage {
				t.Errorf("StatusError = %+v, want status %d message %q", statusError, tc.status, tc.wantMessage)
			}

			if statusError.Method != http.MethodPost || statusError.Path != "/x" {
				t.Errorf("StatusError method/path = %s %s", statusError.Method, statusError.Path)
			}

			if got, want := transport.IsNotFound(err), tc.status == 404; got != want {
				t.Errorf("IsNotFound() = %v, want %v", got, want)
			}
		})
	}
}

func TestDoRetry(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		method       string
		failStatus   int
		failures     int
		retryAfter   string
		wantAttempts int32
		wantErr      bool
	}{
		{name: "get recovers after 503", method: http.MethodGet, failStatus: 503, failures: 2, wantAttempts: 3},
		{name: "get recovers after 429 with retry-after", method: http.MethodGet, failStatus: 429, failures: 1, retryAfter: "0", wantAttempts: 2},
		{name: "get gives up after four attempts", method: http.MethodGet, failStatus: 502, failures: 5, wantAttempts: 4, wantErr: true},
		{name: "post is retried when rate limited", method: http.MethodPost, failStatus: 429, failures: 2, wantAttempts: 3},
		{name: "delete gives up when rate limiting persists", method: http.MethodDelete, failStatus: 429, failures: 9, wantAttempts: 4, wantErr: true},
		{name: "get does not retry 500", method: http.MethodGet, failStatus: 500, failures: 5, wantAttempts: 1, wantErr: true},
		{name: "get does not retry 404", method: http.MethodGet, failStatus: 404, failures: 5, wantAttempts: 1, wantErr: true},
		{name: "post is never retried", method: http.MethodPost, failStatus: 503, failures: 1, wantAttempts: 1, wantErr: true},
		{name: "delete is never retried", method: http.MethodDelete, failStatus: 504, failures: 1, wantAttempts: 1, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var attempts atomic.Int32

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				if int(attempts.Add(1)) <= tc.failures {
					if tc.retryAfter != "" {
						writer.Header().Set("Retry-After", tc.retryAfter)
					}

					writer.WriteHeader(tc.failStatus)

					return
				}

				_, _ = writer.Write([]byte(`{}`))
			}))
			t.Cleanup(server.Close)

			err := newClient(server).Do(t.Context(), tc.method, "/x", nil, nil, nil)
			if (err != nil) != tc.wantErr {
				t.Errorf("Do() error = %v, wantErr %v", err, tc.wantErr)
			}

			if got := attempts.Load(); got != tc.wantAttempts {
				t.Errorf("attempts = %d, want %d", got, tc.wantAttempts)
			}
		})
	}
}

func TestDoRetriesDroppedConnection(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		if attempts.Add(1) == 1 {
			connection, _, hijackErr := writer.(http.Hijacker).Hijack()
			if hijackErr == nil {
				_ = connection.Close()
			}

			return
		}

		_, _ = writer.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(server.Close)

	if err := newClient(server).Do(t.Context(), http.MethodGet, "/x", nil, nil, nil); err != nil {
		t.Fatalf("Do() error = %v", err)
	}

	if got := attempts.Load(); got != 2 {
		t.Errorf("attempts = %d, want 2", got)
	}
}

func TestDoTransportErrors(t *testing.T) {
	t.Parallel()

	listener, listenErr := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if listenErr != nil {
		t.Fatal(listenErr)
	}

	closedAddress := listener.Addr().String()
	_ = listener.Close()

	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		select {
		case <-request.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	t.Cleanup(slow.Close)

	selfSigned := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(`{}`))
	}))
	t.Cleanup(selfSigned.Close)

	cases := []struct {
		name        string
		client      *transport.Client
		wantProblem string
		wantAdvice  string
	}{
		{
			name:        "connection refused",
			client:      transport.New("http://"+closedAddress, transport.WithRetryBackoff(time.Millisecond)),
			wantProblem: "refused the connection",
			wantAdvice:  "unifi ctx get",
		},
		{
			name:        "unknown host",
			client:      transport.New("http://controller.invalid", transport.WithRetryBackoff(time.Millisecond)),
			wantProblem: "cannot be resolved",
			wantAdvice:  "VPN",
		},
		{
			name:        "timeout",
			client:      transport.New(slow.URL, transport.WithTimeout(30*time.Millisecond), transport.WithRetryBackoff(time.Millisecond)),
			wantProblem: "did not answer in time",
			wantAdvice:  "VPN",
		},
		{
			name:        "self-signed certificate",
			client:      transport.New(selfSigned.URL, transport.WithRetryBackoff(time.Millisecond)),
			wantProblem: "not trusted",
			wantAdvice:  "--insecure-skip-tls-verify",
		},
		{
			name:        "missing CA file",
			client:      transport.New(selfSigned.URL, transport.WithCAFile(filepath.Join(t.TempDir(), "missing.pem"))),
			wantProblem: "cannot be read",
			wantAdvice:  "caFile",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := tc.client.Do(t.Context(), http.MethodGet, "/x", nil, nil, nil)
			if err == nil {
				t.Fatal("Do() error = nil, want error")
			}

			if !strings.Contains(err.Error(), tc.wantProblem) {
				t.Errorf("problem = %q, want it to contain %q", err.Error(), tc.wantProblem)
			}

			if advice := strings.Join(err.Advice(), "\n"); !strings.Contains(advice, tc.wantAdvice) {
				t.Errorf("advice = %q, want it to contain %q", advice, tc.wantAdvice)
			}
		})
	}
}

func TestDoTLSOptions(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(`{}`))
	}))
	t.Cleanup(server.Close)

	caFile := filepath.Join(t.TempDir(), "ca.pem")
	block := &pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}

	if writeErr := os.WriteFile(caFile, pem.EncodeToMemory(block), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}

	emptyFile := filepath.Join(t.TempDir(), "empty.pem")
	if writeErr := os.WriteFile(emptyFile, []byte("not a certificate"), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}

	cases := []struct {
		name    string
		option  transport.Option
		wantErr string
	}{
		{name: "skip verify", option: transport.WithInsecureSkipVerify(true)},
		{name: "ca file", option: transport.WithCAFile(caFile)},
		{name: "ca file without certificates", option: transport.WithCAFile(emptyFile), wantErr: "contains no PEM certificate"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := transport.New(server.URL, tc.option).Do(t.Context(), http.MethodGet, "/", nil, nil, nil)

			switch {
			case tc.wantErr == "" && err != nil:
				t.Errorf("Do() error = %v", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Errorf("Do() error = %v, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}

func TestDoDecoding(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		body    string
		wantRaw string
		wantErr string
	}{
		{name: "raw message is copied verbatim", body: `{"a": 1}`, wantRaw: `{"a": 1}`},
		{name: "empty body is fine", body: ``, wantRaw: ``},
		{name: "html is a humane error", body: `<html>login</html>`, wantErr: "not the JSON"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				_, _ = writer.Write([]byte(tc.body))
			}))
			t.Cleanup(server.Close)

			if tc.wantErr != "" {
				var typed map[string]any

				err := newClient(server).Do(t.Context(), http.MethodGet, "/", nil, nil, &typed)
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("Do() error = %v, want it to contain %q", err, tc.wantErr)
				}

				return
			}

			var raw json.RawMessage
			if err := newClient(server).Do(t.Context(), http.MethodGet, "/", nil, nil, &raw); err != nil {
				t.Fatalf("Do() error = %v", err)
			}

			if string(raw) != tc.wantRaw {
				t.Errorf("raw = %q, want %q", raw, tc.wantRaw)
			}
		})
	}
}

func TestDoLogsWithoutSecrets(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)

	var logs bytes.Buffer

	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	client := newClient(server, transport.WithLogger(logger), transport.WithCookie("TOKEN=cookie-secret"))

	_ = client.Do(t.Context(), http.MethodGet, "/logged", nil, nil, nil)

	output := logs.String()

	for _, want := range []string{"method=GET", "path=/logged", "status=503", "duration=", "retrying request"} {
		if !strings.Contains(output, want) {
			t.Errorf("log output misses %q:\n%s", want, output)
		}
	}

	for _, secret := range []string{testKey, "cookie-secret"} {
		if strings.Contains(output, secret) {
			t.Errorf("log output leaks %q", secret)
		}
	}
}

func TestDoCanceled(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Retry-After", "30")
		writer.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(server.Close)

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	started := time.Now()

	err := newClient(server).Do(ctx, http.MethodGet, "/", nil, nil, nil)
	if err == nil {
		t.Fatal("Do() error = nil, want error")
	}

	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Errorf("Do() took %s, want it to stop when the context ends", elapsed)
	}
}

func TestBaseURL(t *testing.T) {
	t.Parallel()

	if got := transport.New("https://example.test/root//").BaseURL(); got != "https://example.test/root" {
		t.Errorf("BaseURL() = %q", got)
	}
}
