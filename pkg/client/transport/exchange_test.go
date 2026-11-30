package transport_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

// sequence answers each request with the next status of a list and repeats
// the last one; it counts the requests it saw.
func sequence(t *testing.T, retryAfter string, statuses ...int) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	seen := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		index := min(int(seen.Add(1)), len(statuses)) - 1

		if retryAfter != "" {
			writer.Header().Set("Retry-After", retryAfter)
		}

		writer.WriteHeader(statuses[index])
		_, _ = writer.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(server.Close)

	return server, seen
}

func TestExchangerRetries(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		statuses     []int
		retryAfter   string
		method       string
		idempotent   bool
		wantStatus   int
		wantRequests int32
	}{
		{name: "idempotent 502 then 200", statuses: []int{502, 200}, method: http.MethodGet, idempotent: true, wantStatus: 200, wantRequests: 2},
		{name: "idempotent 429 with Retry-After then 200", statuses: []int{429, 200}, retryAfter: "1", method: http.MethodGet, idempotent: true, wantStatus: 200, wantRequests: 2},
		{name: "idempotent 503 and 504 then 200", statuses: []int{503, 504, 200}, method: http.MethodDelete, idempotent: true, wantStatus: 200, wantRequests: 3},
		{name: "idempotent gives up after four attempts", statuses: []int{502}, method: http.MethodGet, idempotent: true, wantStatus: 502, wantRequests: transport.MaxAttempts},
		{name: "idempotent does not sit out a long Retry-After", statuses: []int{429, 200}, retryAfter: "600", method: http.MethodGet, idempotent: true, wantStatus: 429, wantRequests: 1},
		{name: "idempotent does not retry a plain 500", statuses: []int{500, 200}, method: http.MethodGet, idempotent: true, wantStatus: 500, wantRequests: 1},
		{name: "idempotent does not retry a 404", statuses: []int{404, 200}, method: http.MethodGet, idempotent: true, wantStatus: 404, wantRequests: 1},
		{name: "a write is sent once on 502", statuses: []int{502, 200}, method: http.MethodPost, wantStatus: 502, wantRequests: 1},
		{name: "a write is sent once on 429", statuses: []int{429, 200}, method: http.MethodPost, wantStatus: 429, wantRequests: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server, seen := sequence(t, tc.retryAfter, tc.statuses...)
			exchanger := transport.NewExchanger("Test API", transport.WithRetryBackoff(time.Millisecond))

			reply, err := exchanger.Send(context.Background(), transport.Exchange{Method: tc.method, URL: server.URL + "/thing", Idempotent: tc.idempotent})
			if err != nil {
				t.Fatalf("Send() error = %v", err)
			}

			if reply.StatusCode != tc.wantStatus || seen.Load() != tc.wantRequests {
				t.Errorf("status %d after %d requests, want %d after %d", reply.StatusCode, seen.Load(), tc.wantStatus, tc.wantRequests)
			}
		})
	}
}

func TestExchangerRetriesDroppedConnections(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		idempotent   bool
		wantErr      bool
		wantRequests int32
	}{
		{name: "idempotent request is repeated", idempotent: true, wantRequests: 2},
		{name: "write is sent once", wantErr: true, wantRequests: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			seen := &atomic.Int32{}
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				if seen.Add(1) > 1 {
					return
				}

				hijacker, _ := writer.(http.Hijacker)
				connection, _, _ := hijacker.Hijack()
				_ = connection.Close()
			}))
			t.Cleanup(server.Close)

			exchanger := transport.NewExchanger("Test API", transport.WithRetryBackoff(time.Millisecond))

			_, err := exchanger.Send(context.Background(), transport.Exchange{Method: http.MethodPost, URL: server.URL, Body: []byte(`{}`), Idempotent: tc.idempotent})
			if (err != nil) != tc.wantErr || seen.Load() != tc.wantRequests {
				t.Errorf("error = %v after %d requests, want failure %v after %d", err, seen.Load(), tc.wantErr, tc.wantRequests)
			}

			if err != nil && !strings.Contains(err.Display(), "The Test API at") {
				t.Errorf("Display() = %q, want it to name the service", err.Display())
			}
		})
	}
}

func TestExchangerRefusesForeignRedirects(t *testing.T) {
	t.Parallel()

	ownPolicyCalls := &atomic.Int32{}

	cases := []struct {
		name       string
		httpClient func() *http.Client
		foreign    bool
		wantStatus int
	}{
		{name: "built client, other origin", httpClient: func() *http.Client { return nil }, foreign: true},
		{name: "injected client, other origin", httpClient: func() *http.Client { return &http.Client{} }, foreign: true},
		{
			name: "injected client with its own policy, other origin", foreign: true,
			httpClient: func() *http.Client {
				return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
					ownPolicyCalls.Add(1)

					return nil
				}}
			},
		},
		{name: "built client, same origin", httpClient: func() *http.Client { return nil }, wantStatus: 200},
		{name: "injected client, same origin", httpClient: func() *http.Client { return &http.Client{} }, wantStatus: 200},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			elsewhere := &atomic.Int32{}
			other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere.Add(1) }))
			t.Cleanup(other.Close)

			origin := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				switch {
				case request.URL.Path == "/landed":
					if request.Header.Get("X-API-KEY") != "secret-key" {
						writer.WriteHeader(http.StatusUnauthorized)
					}
				case tc.foreign:
					http.Redirect(writer, request, other.URL+"/stolen", http.StatusFound)
				default:
					http.Redirect(writer, request, "/landed", http.StatusFound)
				}
			}))
			t.Cleanup(origin.Close)

			injected := tc.httpClient()
			exchanger := transport.NewExchanger("Test API", transport.WithHTTPClient(injected))

			reply, err := exchanger.Send(context.Background(), transport.Exchange{
				Method: http.MethodGet, URL: origin.URL + "/start", Header: http.Header{"X-API-KEY": []string{"secret-key"}}, Idempotent: true,
			})

			if injected != nil && injected.CheckRedirect != nil && ownPolicyCalls.Load() != 0 {
				t.Errorf("the client's own policy ran for a refused redirect")
			}

			if !tc.foreign {
				if err != nil || reply.StatusCode != tc.wantStatus {
					t.Fatalf("Send() = %d, %v; want %d", reply.StatusCode, err, tc.wantStatus)
				}

				return
			}

			var redirectError *transport.RedirectError
			if err == nil || !errors.As(err, &redirectError) || redirectError.To != other.URL {
				t.Fatalf("Send() error = %v, want a RedirectError to %s", err, other.URL)
			}

			if display := err.Display(); !strings.Contains(display, "redirected the request to another origin") || !strings.Contains(display, "unifi ctx get") {
				t.Errorf("Display() = %q", display)
			}

			if elsewhere.Load() != 0 {
				t.Errorf("the other origin received %d requests", elsewhere.Load())
			}
		})
	}
}

func TestExchangerLeavesInjectedClientAlone(t *testing.T) {
	t.Parallel()

	injected := &http.Client{}
	_ = transport.NewExchanger("Test API", transport.WithHTTPClient(injected))

	if injected.CheckRedirect != nil {
		t.Errorf("the injected client was given a redirect policy")
	}
}

func TestExchangerProblems(t *testing.T) {
	t.Parallel()

	big := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(strings.Repeat("x", 64)))
	}))
	t.Cleanup(big.Close)

	looping := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, "/again", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(looping.Close)

	cases := []struct {
		name    string
		url     string
		options []transport.Option
		want    []string
	}{
		{name: "invalid address", url: "http://bad host/", want: []string{"The address of the Test API is not a valid URL.", "unifi ctx get"}},
		{name: "response too large", url: big.URL, options: []transport.Option{transport.WithMaxResponseBytes(16)}, want: []string{"more data than unifi-cli is willing to read"}},
		{name: "redirect loop", url: looping.URL, want: []string{"keeps redirecting"}},
		{name: "broken CA file", url: big.URL, options: []transport.Option{transport.WithCAFile("/does/not/exist.pem")}, want: []string{"CA file"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := transport.NewExchanger("Test API", tc.options...).Send(context.Background(), transport.Exchange{Method: http.MethodGet, URL: tc.url})
			if err == nil {
				t.Fatal("Send() error = nil")
			}

			for _, want := range tc.want {
				if !strings.Contains(err.Display(), want) {
					t.Errorf("Display() = %q, want it to contain %q", err.Display(), want)
				}
			}
		})
	}
}

func TestExchangerSendsHeadersAndBody(t *testing.T) {
	t.Parallel()

	seen := http.Header{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		seen = request.Header.Clone()

		http.SetCookie(writer, &http.Cookie{Name: "session", Value: "abc"})
		writer.WriteHeader(http.StatusTeapot)
	}))
	t.Cleanup(server.Close)

	header := http.Header{"Cookie": []string{"a=b"}}
	reply, err := transport.NewExchanger("Test API", transport.WithUserAgent("agent/1")).Send(context.Background(),
		transport.Exchange{Method: http.MethodPost, URL: server.URL, Header: header, Body: []byte(`{"a":1}`)})

	if err != nil || reply.StatusCode != http.StatusTeapot || len(reply.Cookies) != 1 || reply.Cookies[0].Value != "abc" {
		t.Fatalf("Send() = %+v, %v", reply, err)
	}

	if seen.Get("Cookie") != "a=b" || seen.Get("User-Agent") != "agent/1" || seen.Get("Content-Type") != "application/json" {
		t.Errorf("request headers = %v", seen)
	}

	if len(header) != 1 {
		t.Errorf("the caller's header was changed: %v", header)
	}
}

func TestRetryAfterText(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		header string
		want   string
	}{
		{name: "missing", header: "", want: ""},
		{name: "blank", header: "  ", want: ""},
		{name: "seconds", header: "42", want: "42s"},
		{name: "minutes", header: " 90 ", want: "1m30s"},
		{name: "date", header: "Wed, 21 Oct 2026 07:28:00 GMT", want: "until Wed, 21 Oct 2026 07:28:00 GMT"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := transport.RetryAfterText(tc.header); got != tc.want {
				t.Errorf("RetryAfterText(%q) = %q, want %q", tc.header, got, tc.want)
			}
		})
	}
}
