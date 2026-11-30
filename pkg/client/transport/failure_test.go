package transport_test

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

// capture is a slog handler that keeps every record at info and above, the
// default level of the application log.
type capture struct {
	mutex   sync.Mutex
	records []captured
}

type captured struct {
	level      slog.Level
	message    string
	attributes map[string]string
}

func (capture *capture) Enabled(_ context.Context, level slog.Level) bool {
	return level >= slog.LevelInfo
}

func (capture *capture) Handle(_ context.Context, record slog.Record) error {
	entry := captured{level: record.Level, message: record.Message, attributes: map[string]string{}}

	record.Attrs(func(attribute slog.Attr) bool {
		entry.attributes[attribute.Key] = attribute.Value.String()

		return true
	})

	capture.mutex.Lock()
	defer capture.mutex.Unlock()

	capture.records = append(capture.records, entry)

	return nil
}

func (capture *capture) WithAttrs([]slog.Attr) slog.Handler { return capture }

func (capture *capture) WithGroup(string) slog.Handler { return capture }

// failures returns the "request failed" records and everything logged, as
// one string to search for secrets.
func (capture *capture) failures() ([]captured, string) {
	capture.mutex.Lock()
	defer capture.mutex.Unlock()

	var (
		failed []captured
		all    strings.Builder
	)

	for _, record := range capture.records {
		all.WriteString(record.message)

		for key, value := range record.attributes {
			all.WriteString(" " + key + "=" + value)
		}

		if record.message == "request failed" {
			failed = append(failed, record)
		}
	}

	return failed, all.String()
}

const (
	logSecretKey    = "secret-api-key-123"
	logSecretCookie = "TOKEN=secret-cookie-456"
	logSecretQuery  = "secret-query-789"
	logSecretBody   = "secret-body-abc"
)

func closedAddress(t *testing.T) string {
	t.Helper()

	listener, listenErr := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if listenErr != nil {
		t.Fatal(listenErr)
	}

	address := listener.Addr().String()
	_ = listener.Close()

	return address
}

func TestFailedRequestsReachTheDefaultLog(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		method       string
		status       int
		body         string
		unreachable  bool
		wantLevel    slog.Level
		wantAttempts string
		wantMessage  string
		wantFailures int
	}{
		{name: "success leaves nothing at info", method: http.MethodGet, status: 200, body: `{}`, wantFailures: 0},
		{name: "forbidden write", method: http.MethodPut, status: 403, body: `{"message":"view-only administrator"}`, wantLevel: slog.LevelWarn, wantAttempts: "1", wantMessage: "view-only administrator", wantFailures: 1},
		{name: "not found", method: http.MethodGet, status: 404, body: `{"meta":{"rc":"error","msg":"api.err.NotFound"}}`, wantLevel: slog.LevelWarn, wantAttempts: "1", wantMessage: "api.err.NotFound", wantFailures: 1},
		{name: "server error", method: http.MethodPost, status: 500, body: `<html>boom</html>`, wantLevel: slog.LevelError, wantAttempts: "1", wantFailures: 1},
		{name: "unavailable after every retry", method: http.MethodGet, status: 503, body: ``, wantLevel: slog.LevelError, wantAttempts: "4", wantFailures: 1},
		{name: "rate limited after every retry", method: http.MethodGet, status: 429, body: `{"message":"slow down"}`, wantLevel: slog.LevelWarn, wantAttempts: "4", wantMessage: "slow down", wantFailures: 1},
		{name: "server not reachable", method: http.MethodGet, unreachable: true, wantLevel: slog.LevelError, wantAttempts: "1", wantFailures: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("Set-Cookie", "SESSION=secret-response-cookie")
				writer.WriteHeader(tc.status)
				_, _ = writer.Write([]byte(tc.body))
			}))
			t.Cleanup(server.Close)

			target := server.URL
			if tc.unreachable {
				target = "http://" + closedAddress(t)
			}

			logs := &capture{}
			client := transport.New(target,
				transport.WithAPIKey(logSecretKey), transport.WithCookie(logSecretCookie),
				transport.WithHeaders(map[string]string{"Authorization": "Bearer secret-header-def"}),
				transport.WithLogger(slog.New(logs)), transport.WithRetryBackoff(time.Millisecond),
			)

			var body any
			if tc.method != http.MethodGet {
				body = map[string]string{"passphrase": logSecretBody}
			}

			_ = client.Do(t.Context(), tc.method, "/api/s/default/rest/device/abc", url.Values{"token": {logSecretQuery}}, body, nil)

			failed, everything := logs.failures()
			if len(failed) != tc.wantFailures {
				t.Fatalf("%d failure lines, want %d: %s", len(failed), tc.wantFailures, everything)
			}

			for _, secret := range []string{logSecretKey, "secret-cookie-456", logSecretQuery, logSecretBody, "secret-header-def", "secret-response-cookie", "token="} {
				if strings.Contains(everything, secret) {
					t.Errorf("the log contains %q: %s", secret, everything)
				}
			}

			if tc.wantFailures == 0 {
				if everything != "" {
					t.Errorf("a successful request logged at info or above: %s", everything)
				}

				return
			}

			line := failed[0]

			wantStatus := "0"
			if !tc.unreachable {
				wantStatus = strconv.Itoa(tc.status)
			}

			checks := map[string]string{
				"method": tc.method, "path": "/api/s/default/rest/device/abc", "status": wantStatus, "attempts": tc.wantAttempts,
			}

			for key, want := range checks {
				if line.attributes[key] != want {
					t.Errorf("%s = %q, want %q", key, line.attributes[key], want)
				}
			}

			if line.level != tc.wantLevel || line.attributes["duration"] == "" || line.attributes["message"] != tc.wantMessage {
				t.Errorf("level %s, duration %q, message %q; want level %s and message %q",
					line.level, line.attributes["duration"], line.attributes["message"], tc.wantLevel, tc.wantMessage)
			}

			if tc.unreachable && line.attributes["error"] == "" {
				t.Errorf("an unreachable server left no cause in the log: %+v", line.attributes)
			}
		})
	}
}

func TestCanceledRequestIsNotLoggedAsAFailure(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		<-request.Context().Done()
	}))
	t.Cleanup(server.Close)

	logs := &capture{}
	ctx, cancel := context.WithCancel(t.Context())

	time.AfterFunc(30*time.Millisecond, cancel)

	_ = transport.New(server.URL, transport.WithLogger(slog.New(logs))).Do(ctx, http.MethodGet, "/slow", nil, nil, nil)

	if failed, everything := logs.failures(); len(failed) != 0 {
		t.Errorf("a request the caller canceled was logged as a failure: %s", everything)
	}
}

func TestExchangerLogsFailedRequests(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		status      int
		idempotent  bool
		unreachable bool
		wantLevel   slog.Level
		wantLines   int
		wantTries   string
	}{
		{name: "success", status: 200, wantLines: 0},
		{name: "rejected sign-in", status: 401, wantLevel: slog.LevelWarn, wantLines: 1, wantTries: "1"},
		{name: "server error, sent once", status: 502, wantLevel: slog.LevelError, wantLines: 1, wantTries: "1"},
		{name: "server error after every retry", status: 502, idempotent: true, wantLevel: slog.LevelError, wantLines: 1, wantTries: "4"},
		{name: "not reachable", unreachable: true, wantLevel: slog.LevelError, wantLines: 1, wantTries: "1"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(tc.status)
				_, _ = writer.Write([]byte(`{"message":"no"}`))
			}))
			t.Cleanup(server.Close)

			target := server.URL
			if tc.unreachable {
				target = "http://" + closedAddress(t)
			}

			logs := &capture{}
			exchanger := transport.NewExchanger("Site Manager API", transport.WithLogger(slog.New(logs)), transport.WithRetryBackoff(time.Millisecond))

			_, _ = exchanger.Send(t.Context(), transport.Exchange{
				Method: http.MethodPost, URL: target + "/v1/api-keys?token=" + logSecretQuery,
				Header:     http.Header{"X-Api-Key": {logSecretKey}, "Cookie": {logSecretCookie}},
				Body:       []byte(`{"password":"` + logSecretBody + `"}`),
				Idempotent: tc.idempotent,
			})

			failed, everything := logs.failures()
			if len(failed) != tc.wantLines {
				t.Fatalf("%d failure lines, want %d: %s", len(failed), tc.wantLines, everything)
			}

			for _, secret := range []string{logSecretKey, "secret-cookie-456", logSecretQuery, logSecretBody} {
				if strings.Contains(everything, secret) {
					t.Errorf("the log contains %q: %s", secret, everything)
				}
			}

			if tc.wantLines == 0 {
				return
			}

			line := failed[0]
			if line.level != tc.wantLevel || line.attributes["method"] != http.MethodPost || line.attributes["path"] != "/v1/api-keys" ||
				line.attributes["attempts"] != tc.wantTries || line.attributes["service"] != "Site Manager API" || line.attributes["duration"] == "" {
				t.Errorf("line = %s %+v", line.level, line.attributes)
			}

			if !tc.unreachable && (line.attributes["status"] != strconv.Itoa(tc.status) || line.attributes["message"] != "no") {
				t.Errorf("status %q, message %q", line.attributes["status"], line.attributes["message"])
			}
		})
	}
}
