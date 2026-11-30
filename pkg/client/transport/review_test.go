package transport_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
)

func TestRedirectsNeverCarryTheAPIKeyElsewhere(t *testing.T) {
	t.Parallel()

	var leaked atomic.Int32

	elsewhere := func(t *testing.T, tls bool) *httptest.Server {
		t.Helper()

		handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.Header.Get("X-API-KEY") != "" || request.Header.Get("Cookie") != "" {
				leaked.Add(1)
			}

			_, _ = writer.Write([]byte(`{"stolen":true}`))
		})

		server := httptest.NewUnstartedServer(handler)
		if tls {
			server.StartTLS()
		} else {
			server.Start()
		}

		t.Cleanup(server.Close)

		return server
	}

	cases := []struct {
		name        string
		targetTLS   bool
		sameOrigin  int
		injected    bool
		wantErr     string
		wantAdvice  string
		wantFollows bool
	}{
		{name: "another host over https", targetTLS: true, wantErr: "redirected the request to", wantAdvice: "captive portal"},
		{name: "downgrade to http", targetTLS: false, wantErr: "redirected the request to", wantAdvice: "unifi ctx get"},
		{name: "another host with an injected client", targetTLS: true, injected: true, wantErr: "redirected the request to", wantAdvice: "proxy"},
		{name: "same origin is followed", sameOrigin: 3, wantFollows: true},
		{name: "same origin loop", sameOrigin: 50, wantErr: "keeps redirecting", wantAdvice: "login page"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			target := elsewhere(t, tc.targetTLS)

			var hops atomic.Int32

			origin := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				switch {
				case tc.sameOrigin == 0:
					http.Redirect(writer, request, target.URL+"/landing", http.StatusFound)
				case int(hops.Add(1)) <= tc.sameOrigin:
					http.Redirect(writer, request, "/again", http.StatusTemporaryRedirect)
				default:
					_, _ = writer.Write([]byte(`{"ok":true}`))
				}
			}))
			t.Cleanup(origin.Close)

			setters := []transport.Option{transport.WithAPIKey("secret-key"), transport.WithCookie("TOKEN=secret"), transport.WithInsecureSkipVerify(true)}
			if tc.injected {
				setters = append(setters, transport.WithHTTPClient(origin.Client()))
			}

			var out map[string]any

			err := transport.New(origin.URL, setters...).Do(t.Context(), http.MethodGet, "/start", nil, nil, &out)

			if tc.wantFollows {
				if err != nil || out["ok"] != true {
					t.Errorf("Do() = %v, %v", out, err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Display(), tc.wantErr) || !strings.Contains(err.Display(), tc.wantAdvice) {
				t.Fatalf("Do() error = %v, want %q with advice %q", err, tc.wantErr, tc.wantAdvice)
			}

			if tc.sameOrigin == 0 {
				var redirectError *transport.RedirectError
				if !errors.As(err, &redirectError) || !strings.Contains(err.Error(), strings.TrimPrefix(strings.TrimPrefix(target.URL, "https://"), "http://")) {
					t.Errorf("error = %v, want a RedirectError naming %s", err, target.URL)
				}
			}

			if out["stolen"] != nil {
				t.Errorf("the redirect was followed: %v", out)
			}
		})
	}

	t.Cleanup(func() {
		if leaked.Load() != 0 {
			t.Errorf("the API key or cookie reached another origin %d times", leaked.Load())
		}
	})
}

func TestHTTPClientRefusesForeignRedirects(t *testing.T) {
	t.Parallel()

	var sawHeader atomic.Bool

	target := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		sawHeader.Store(request.Header.Get("X-API-KEY") != "")
	}))
	t.Cleanup(target.Close)

	origin := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, target.URL, http.StatusFound)
	}))
	t.Cleanup(origin.Close)

	httpClient, buildErr := transport.HTTPClient()
	if buildErr != nil {
		t.Fatal(buildErr)
	}

	request, requestErr := http.NewRequestWithContext(t.Context(), http.MethodGet, origin.URL, nil)
	if requestErr != nil {
		t.Fatal(requestErr)
	}

	request.Header.Set("X-API-KEY", "secret-key")

	response, doErr := httpClient.Do(request)
	if doErr == nil {
		_ = response.Body.Close()

		t.Fatal("the shared HTTP client followed a redirect to another origin")
	}

	var redirectError *transport.RedirectError
	if !errors.As(doErr, &redirectError) || sawHeader.Load() {
		t.Errorf("error = %v, header leaked = %v", doErr, sawHeader.Load())
	}
}

func TestSuccessThatIsNotJSON(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		body    string
		raw     bool
		wantErr bool
	}{
		{name: "login page into a struct", body: "<html><body>Sign in</body></html>", wantErr: true},
		{name: "login page into a raw message", body: "<html><body>Sign in</body></html>", raw: true, wantErr: true},
		{name: "truncated JSON into a raw message", body: `{"data":[`, raw: true, wantErr: true},
		{name: "JSON into a raw message", body: `{"data":[]}`, raw: true},
		{name: "empty body", body: "", raw: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				_, _ = writer.Write([]byte(tc.body))
			}))
			t.Cleanup(server.Close)

			var (
				typed map[string]any
				raw   json.RawMessage
				out   any = &typed
			)

			if tc.raw {
				out = &raw
			}

			err := transport.New(server.URL).Do(t.Context(), http.MethodGet, "/", nil, nil, out)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Do() error = %v, wantErr %v", err, tc.wantErr)
			}

			if tc.wantErr && (!strings.Contains(err.Display(), "not the JSON") || !strings.Contains(err.Display(), "login page") || len(raw) != 0) {
				t.Errorf("error = %v, raw = %q", err, raw)
			}
		})
	}
}

func TestOversizedResponseIsNamedAsSuch(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		size    int
		wantErr bool
	}{
		{name: "below the cap", size: 1000},
		{name: "exactly the cap", size: 1024},
		{name: "one byte over", size: 1025, wantErr: true},
		{name: "far over", size: 100_000, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			body := `"` + strings.Repeat("a", tc.size-2) + `"`
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				_, _ = writer.Write([]byte(body))
			}))
			t.Cleanup(server.Close)

			var out string

			err := transport.New(server.URL, transport.WithMaxResponseBytes(1024)).Do(t.Context(), http.MethodGet, "/big", nil, nil, &out)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Do() error = %v, wantErr %v", err, tc.wantErr)
			}

			if !tc.wantErr {
				return
			}

			var tooLarge *transport.TooLargeError
			if !errors.As(err, &tooLarge) || tooLarge.Limit != 1024 || !strings.Contains(err.Display(), "too large") || strings.Contains(err.Display(), "not the JSON") {
				t.Errorf("error = %v, want a TooLargeError and no complaint about JSON", err)
			}
		})
	}
}

func TestServerMessageIsCutAtACharacter(t *testing.T) {
	t.Parallel()

	for _, filler := range []string{"é", "日本", "🙂", "a"} {
		// 299 ASCII bytes put the 300-byte cut inside the first filler
		// character whenever that is longer than one byte.
		message := strings.Repeat("x", 299) + strings.Repeat(filler, 50)

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(writer).Encode(map[string]string{"message": message})
		}))

		err := transport.New(server.URL).Do(t.Context(), http.MethodGet, "/", nil, nil, nil)

		server.Close()

		var statusError *transport.StatusError
		if !errors.As(err, &statusError) {
			t.Fatalf("error = %v", err)
		}

		if !utf8.ValidString(statusError.Message) || !strings.HasSuffix(statusError.Message, "…") || len(statusError.Message) > 300+len("…") {
			t.Errorf("filler %q: message of %d bytes is cut inside a character or too long: %q", filler, len(statusError.Message), statusError.Message[290:])
		}
	}
}

func TestWaitingReadsShareAFailure(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		<-release
		writer.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	client := transport.New(server.URL, transport.WithCacheTTL(time.Second), transport.WithMaxConcurrency(16))

	var (
		group    sync.WaitGroup
		failures atomic.Int32
	)

	for range 10 {
		group.Go(func() {
			if err := client.Do(t.Context(), http.MethodGet, "/down", nil, nil, nil); err != nil && transport.IsStatus(err, http.StatusInternalServerError) {
				failures.Add(1)
			}
		})
	}

	for requests.Load() == 0 {
		time.Sleep(time.Millisecond)
	}

	time.Sleep(30 * time.Millisecond)
	close(release)
	group.Wait()

	if failures.Load() != 10 || requests.Load() != 1 {
		t.Errorf("%d callers failed over %d requests, want 10 callers sharing 1 request", failures.Load(), requests.Load())
	}

	// The failure is shared but not remembered.
	_ = client.Do(t.Context(), http.MethodGet, "/down", nil, nil, nil)

	if requests.Load() != 2 {
		t.Errorf("a failure was served from memory: %d requests", requests.Load())
	}
}
