package transport_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

// upstream is a test server that counts what reaches it.
type upstream struct {
	server   *httptest.Server
	requests atomic.Int32
	inFlight atomic.Int32
	peak     atomic.Int32
}

func newUpstream(t *testing.T, handle http.HandlerFunc) *upstream {
	t.Helper()

	created := &upstream{}
	created.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		created.requests.Add(1)

		now := created.inFlight.Add(1)
		for peak := created.peak.Load(); now > peak && !created.peak.CompareAndSwap(peak, now); peak = created.peak.Load() {
		}

		defer created.inFlight.Add(-1)

		handle(writer, request)
	}))
	t.Cleanup(created.server.Close)

	return created
}

func (upstream *upstream) client(extra ...transport.Option) *transport.Client {
	setters := append([]transport.Option{transport.WithRetryBackoff(time.Millisecond)}, extra...)

	return transport.New(upstream.server.URL, setters...)
}

func slowJSON(delay time.Duration) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		time.Sleep(delay)
		_, _ = fmt.Fprintf(writer, `{"path":%q}`, request.URL.RequestURI())
	}
}

func TestConcurrentIdenticalReadsShareOneRequest(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		ttl  time.Duration
		want int32
	}{
		{name: "with a cache", ttl: 2 * time.Second, want: 1},
		{name: "without a cache every read goes upstream", ttl: 0, want: 12},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			upstream := newUpstream(t, slowJSON(40*time.Millisecond))
			client := upstream.client(transport.WithCacheTTL(tc.ttl), transport.WithMaxConcurrency(12))

			var group sync.WaitGroup

			for range 12 {
				group.Go(func() {
					var out struct {
						Path string `json:"path"`
					}

					if err := client.Do(t.Context(), http.MethodGet, "/devices", url.Values{"limit": {"200"}}, nil, &out); err != nil || out.Path != "/devices?limit=200" {
						t.Errorf("Do() = %+v, %v", out, err)
					}
				})
			}

			group.Wait()

			if got := upstream.requests.Load(); got != tc.want {
				t.Errorf("upstream saw %d requests, want %d", got, tc.want)
			}
		})
	}
}

func TestCacheReusesAndForgets(t *testing.T) {
	t.Parallel()

	var now atomic.Int64

	clock := func() time.Time { return time.Unix(1_700_000_000, 0).Add(time.Duration(now.Load())) }
	upstream := newUpstream(t, func(writer http.ResponseWriter, request *http.Request) {
		if strings.HasPrefix(request.URL.Path, "/broken") {
			writer.WriteHeader(http.StatusInternalServerError)

			return
		}

		_, _ = writer.Write([]byte(`{"ok":true}`))
	})
	client := upstream.client(transport.WithCacheTTL(2*time.Second), transport.WithClock(clock))

	read := func(method, path string, query url.Values, body any) {
		t.Helper()

		var raw json.RawMessage

		var err error
		if method == http.MethodGet {
			err = asError(client.Do(t.Context(), method, path, query, body, &raw))
		} else {
			err = asError(client.Query(t.Context(), method, path, query, body, &raw))
		}

		if err != nil || string(raw) != `{"ok":true}` {
			t.Fatalf("%s %s = %s, %v", method, path, raw, err)
		}
	}

	steps := []struct {
		name string
		act  func()
		want int32
	}{
		{name: "first read", act: func() { read(http.MethodGet, "/a", nil, nil) }, want: 1},
		{name: "repeat is served from memory", act: func() { read(http.MethodGet, "/a", nil, nil) }, want: 1},
		{name: "another query is another response", act: func() { read(http.MethodGet, "/a", url.Values{"offset": {"200"}}, nil) }, want: 2},
		{name: "another path is another response", act: func() { read(http.MethodGet, "/b", nil, nil) }, want: 3},
		{name: "a read-only POST is remembered", act: func() { read(http.MethodPost, "/log", nil, map[string]any{"page": 0}) }, want: 4},
		{name: "and repeated from memory", act: func() { read(http.MethodPost, "/log", nil, map[string]any{"page": 0}) }, want: 4},
		{name: "another body is another response", act: func() { read(http.MethodPost, "/log", nil, map[string]any{"page": 1}) }, want: 5},
		{name: "still fresh just before the time to live", act: func() { now.Store(int64(1900 * time.Millisecond)); read(http.MethodGet, "/a", nil, nil) }, want: 5},
		{name: "expired after the time to live", act: func() { now.Store(int64(2100 * time.Millisecond)); read(http.MethodGet, "/a", nil, nil) }, want: 6},
		{name: "errors are not remembered", act: func() {
			for range 2 {
				if err := client.Do(t.Context(), http.MethodGet, "/broken", nil, nil, nil); err == nil {
					t.Errorf("reading /broken succeeded")
				}
			}
		}, want: 8},
		{name: "a failed write keeps the memory", act: func() {
			_ = client.Do(t.Context(), http.MethodPut, "/broken/1", nil, map[string]any{}, nil)
			read(http.MethodGet, "/a", nil, nil)
		}, want: 9},
		{name: "a write forgets everything", act: func() {
			if err := client.Do(t.Context(), http.MethodPost, "/things", nil, map[string]any{}, nil); err != nil {
				t.Errorf("write failed: %v", err)
			}

			read(http.MethodGet, "/a", nil, nil)
			read(http.MethodGet, "/b", nil, nil)
		}, want: 12},
		{name: "Invalidate forgets everything", act: func() { client.Invalidate(); read(http.MethodGet, "/a", nil, nil) }, want: 13},
	}

	for _, step := range steps {
		step.act()

		if got := upstream.requests.Load(); got != step.want {
			t.Fatalf("%s: upstream saw %d requests, want %d", step.name, got, step.want)
		}
	}
}

func asError(err interface{ Error() string }) error {
	if err == nil {
		return nil
	}

	return err.(error)
}

func TestCacheIsBounded(t *testing.T) {
	t.Parallel()

	upstream := newUpstream(t, slowJSON(0))
	client := upstream.client(transport.WithCacheTTL(time.Hour))

	for index := range 300 {
		if err := client.Do(t.Context(), http.MethodGet, fmt.Sprintf("/item/%d", index), nil, nil, nil); err != nil {
			t.Fatal(err)
		}
	}

	// The most recent responses are still remembered, the first ones are not.
	_ = client.Do(t.Context(), http.MethodGet, "/item/299", nil, nil, nil)
	if got := upstream.requests.Load(); got != 300 {
		t.Errorf("a recent response was dropped: %d requests", got)
	}

	_ = client.Do(t.Context(), http.MethodGet, "/item/0", nil, nil, nil)
	if got := upstream.requests.Load(); got != 301 {
		t.Errorf("the oldest response was kept beyond the bound: %d requests", got)
	}
}

func TestWriteDuringReadKeepsTheReadOutOfTheCache(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	upstream := newUpstream(t, func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet && request.URL.Path == "/slow" {
			<-release
		}

		_, _ = writer.Write([]byte(`{}`))
	})
	client := upstream.client(transport.WithCacheTTL(time.Hour))

	var group sync.WaitGroup

	group.Go(func() { _ = client.Do(t.Context(), http.MethodGet, "/slow", nil, nil, nil) })

	for upstream.requests.Load() == 0 {
		time.Sleep(time.Millisecond)
	}

	if err := client.Do(t.Context(), http.MethodPost, "/write", nil, map[string]any{}, nil); err != nil {
		t.Fatal(err)
	}

	close(release)
	group.Wait()

	_ = client.Do(t.Context(), http.MethodGet, "/slow", nil, nil, nil)

	if got := upstream.requests.Load(); got != 3 {
		t.Errorf("a read that overlapped a write was served from memory: %d requests, want 3", got)
	}
}

func TestMaxConcurrency(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		limit int
		want  int32
	}{
		{name: "default", limit: 0, want: transport.DefaultMaxConcurrency},
		{name: "two", limit: 2, want: 2},
		{name: "one", limit: 1, want: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			upstream := newUpstream(t, slowJSON(15*time.Millisecond))
			client := upstream.client(transport.WithMaxConcurrency(tc.limit))

			var group sync.WaitGroup

			for index := range 24 {
				group.Go(func() {
					if err := client.Do(t.Context(), http.MethodGet, fmt.Sprintf("/item/%d", index), nil, nil, nil); err != nil {
						t.Errorf("Do() error = %v", err)
					}
				})
			}

			group.Wait()

			if peak := upstream.peak.Load(); peak != tc.want {
				t.Errorf("peak in flight = %d, want %d", peak, tc.want)
			}
		})
	}
}

func TestRateLimitLowersConcurrency(t *testing.T) {
	t.Parallel()

	var limited atomic.Int32

	upstream := newUpstream(t, func(writer http.ResponseWriter, _ *http.Request) {
		if limited.Add(1) <= 3 {
			writer.WriteHeader(http.StatusTooManyRequests)

			return
		}

		_, _ = writer.Write([]byte(`{}`))
	})

	var logs bytes.Buffer

	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	client := upstream.client(transport.WithMaxConcurrency(6), transport.WithLogger(logger))

	steps := []struct {
		name      string
		wantLimit int
		wantLines int
	}{
		{name: "three rate limits halve from six to three to one and stop there", wantLimit: 1, wantLines: 2},
		{name: "success does not raise it again", wantLimit: 1, wantLines: 2},
	}

	for _, step := range steps {
		if err := client.Do(t.Context(), http.MethodGet, "/x", nil, nil, nil); err != nil {
			t.Fatalf("%s: Do() error = %v", step.name, err)
		}

		if got := client.MaxConcurrency(); got != step.wantLimit {
			t.Errorf("%s: concurrency = %d, want %d", step.name, got, step.wantLimit)
		}

		if lines := strings.Count(logs.String(), "rate limiting"); lines != step.wantLines {
			t.Errorf("%s: %d throttle lines, want %d:\n%s", step.name, lines, step.wantLines, logs.String())
		}
	}

	if !strings.Contains(logs.String(), "level=INFO") || !strings.Contains(logs.String(), "concurrency=3") {
		t.Errorf("throttle log = %s", logs.String())
	}
}

func TestRetryWaits(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		retryAfter string
		failures   int32
		backoff    time.Duration
		wantMin    time.Duration
		wantMax    time.Duration
		wantErr    string
	}{
		{name: "the client's own backoff doubles with jitter", failures: 3, backoff: 40 * time.Millisecond, wantMin: 220 * time.Millisecond, wantMax: 600 * time.Millisecond},
		{name: "one rate limit costs about one backoff, not seconds", failures: 1, backoff: 50 * time.Millisecond, wantMin: 40 * time.Millisecond, wantMax: 400 * time.Millisecond},
		{name: "Retry-After in seconds is honored exactly", retryAfter: "1", failures: 1, backoff: time.Millisecond, wantMin: time.Second, wantMax: 1900 * time.Millisecond},
		{name: "Retry-After as a date is honored", retryAfter: "date", failures: 1, backoff: time.Millisecond, wantMin: 900 * time.Millisecond, wantMax: 2900 * time.Millisecond},
		{name: "an excessive Retry-After fails at once", retryAfter: "3600", failures: 1, backoff: time.Millisecond, wantMax: 500 * time.Millisecond, wantErr: "asks to wait 1h0m0s"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var seen atomic.Int32

			upstream := newUpstream(t, func(writer http.ResponseWriter, _ *http.Request) {
				if seen.Add(1) > tc.failures {
					_, _ = writer.Write([]byte(`{}`))

					return
				}

				switch tc.retryAfter {
				case "":
				case "date":
					writer.Header().Set("Retry-After", time.Now().Add(2*time.Second).UTC().Format(http.TimeFormat))
				default:
					writer.Header().Set("Retry-After", tc.retryAfter)
				}

				writer.WriteHeader(http.StatusTooManyRequests)
			})

			started := time.Now()
			err := transport.New(upstream.server.URL, transport.WithRetryBackoff(tc.backoff)).Do(t.Context(), http.MethodGet, "/x", nil, nil, nil)
			elapsed := time.Since(started)

			switch {
			case tc.wantErr == "" && err != nil:
				t.Errorf("Do() error = %v", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Display(), tc.wantErr) || !transport.IsStatus(err, http.StatusTooManyRequests)):
				t.Errorf("Do() error = %v, want %q", err, tc.wantErr)
			}

			if elapsed < tc.wantMin || elapsed > tc.wantMax {
				t.Errorf("took %s, want between %s and %s", elapsed, tc.wantMin, tc.wantMax)
			}
		})
	}
}

func TestDefaultBackoffNeverStallsForSeconds(t *testing.T) {
	t.Parallel()

	if transport.DefaultRetryBackoff != 500*time.Millisecond || transport.MaxAttempts != 4 {
		t.Errorf("defaults = %s, %d attempts; want 500 ms, 1 s, 2 s between 4 attempts", transport.DefaultRetryBackoff, transport.MaxAttempts)
	}
}

func TestHTTPClientIsTunedForReuse(t *testing.T) {
	t.Parallel()

	httpClient, err := transport.HTTPClient(transport.WithMaxConcurrency(24))
	if err != nil {
		t.Fatal(err)
	}

	tuned, isTransport := httpClient.Transport.(*http.Transport)
	if !isTransport {
		t.Fatalf("transport is %T", httpClient.Transport)
	}

	checks := []struct {
		name string
		ok   bool
	}{
		{name: "keep-alives", ok: !tuned.DisableKeepAlives && tuned.IdleConnTimeout > 0},
		{name: "idle connections per host cover the concurrency", ok: tuned.MaxIdleConnsPerHost >= 24},
		{name: "HTTP/2 where offered", ok: tuned.ForceAttemptHTTP2},
		{name: "TLS session resumption", ok: tuned.TLSClientConfig != nil && tuned.TLSClientConfig.ClientSessionCache != nil},
		{name: "timeouts", ok: tuned.TLSHandshakeTimeout > 0 && tuned.ResponseHeaderTimeout > 0 && httpClient.Timeout > 0},
	}

	for _, check := range checks {
		if !check.ok {
			t.Errorf("%s: not configured", check.name)
		}
	}
}

func TestConnectionsAreReused(t *testing.T) {
	t.Parallel()

	var connections atomic.Int32

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(`{}`))
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	server.StartTLS()
	t.Cleanup(server.Close)

	client := transport.New(server.URL, transport.WithInsecureSkipVerify(true), transport.WithMaxConcurrency(1))

	for index := range 20 {
		if err := client.Do(t.Context(), http.MethodGet, fmt.Sprintf("/item/%d", index), nil, nil, nil); err != nil {
			t.Fatal(err)
		}
	}

	if got := connections.Load(); got != 1 {
		t.Errorf("20 sequential requests opened %d connections, want 1", got)
	}
}
