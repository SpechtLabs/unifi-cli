package main

import (
	"bytes"
	"context"
	"crypto/x509"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller/cloud"
)

func freeAddress(t *testing.T) string {
	t.Helper()

	listener, listenErr := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if listenErr != nil {
		t.Fatal(listenErr)
	}

	address := listener.Addr().String()
	_ = listener.Close()

	return address
}

func TestRunServesUntilCanceled(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		flags []string
	}{
		{name: "https with a self-signed certificate", flags: nil},
		{name: "plain http", flags: []string{"--tls=false"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// Another process can take the port between freeAddress and
			// the server's own listen, so a start that loses that race is
			// repeated on a fresh port.
			const attempts = 5

			var (
				flags    []string
				cancel   context.CancelFunc
				finished chan error
				logs     *lockedBuffer
			)

			for attempt := 1; ; attempt++ {
				flags = append([]string{"--listen", freeAddress(t), "--deterministic"}, tc.flags...)
				logs = &lockedBuffer{}
				finished = make(chan error, 1)

				var ctx context.Context

				ctx, cancel = context.WithCancel(t.Context())

				go func() { finished <- run(ctx, flags, logs) }()

				select {
				case runErr := <-finished:
					cancel()

					if attempt < attempts && runErr != nil && strings.Contains(runErr.Error(), "address already in use") {
						continue
					}

					t.Fatalf("run() returned before it was canceled: %v", runErr)
				case <-time.After(200 * time.Millisecond):
				}

				break
			}

			healthy := false
			for range 100 {
				if run(t.Context(), append(flags, "--healthcheck"), io.Discard) == nil {
					healthy = true

					break
				}

				time.Sleep(50 * time.Millisecond)
			}

			cancel()

			select {
			case runErr := <-finished:
				if runErr != nil {
					t.Errorf("run() error = %v", runErr)
				}
			case <-time.After(15 * time.Second):
				t.Fatal("run() did not return after its context was canceled")
			}

			if !healthy {
				t.Errorf("the server never became healthy; logs:\n%s", logs.String())
			}

			for _, want := range []string{"mock controller listening", "shutting down"} {
				if !strings.Contains(logs.String(), want) {
					t.Errorf("logs miss %q:\n%s", want, logs.String())
				}
			}
		})
	}
}

func TestRunRejectsBadInput(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		flags   []string
		wantErr bool
	}{
		{name: "help is not an error", flags: []string{"--help"}},
		{name: "unknown flag", flags: []string{"--nope"}, wantErr: true},
		{name: "healthcheck without a server", flags: []string{"--listen", "127.0.0.1:1", "--healthcheck"}, wantErr: true},
		{name: "healthcheck with a malformed address", flags: []string{"--listen", "nonsense", "--healthcheck"}, wantErr: true},
		{name: "address in use", flags: []string{"--listen", "256.0.0.1:99999", "--tls=false"}, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			runErr := run(t.Context(), tc.flags, io.Discard)
			if (runErr != nil) != tc.wantErr {
				t.Errorf("run() error = %v, wantErr %v", runErr, tc.wantErr)
			}
		})
	}
}

func TestHandler(t *testing.T) {
	t.Parallel()

	parsed := settings{apiKey: "owner", readOnlyAPIKey: "viewer", deterministic: true}
	server := httptest.NewServer(newHandler(parsed, slog.New(slog.DiscardHandler)))
	t.Cleanup(server.Close)

	cases := []struct {
		name string
		path string
		key  string
		want int
	}{
		{name: "health", path: healthPath, want: 200},
		{name: "controller status", path: "/status", want: 200},
		{name: "configured key", path: mockcontroller.PathPrefix + "/integration/v1/sites", key: "owner", want: 200},
		{name: "read-only key", path: mockcontroller.PathPrefix + "/integration/v1/sites", key: "viewer", want: 200},
		{name: "default key is not accepted", path: mockcontroller.PathPrefix + "/integration/v1/sites", key: mockcontroller.DefaultAPIKey, want: 401},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request, requestErr := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+tc.path, nil)
			if requestErr != nil {
				t.Fatal(requestErr)
			}

			request.Header.Set("X-API-KEY", tc.key)

			response, doErr := server.Client().Do(request)
			if doErr != nil {
				t.Fatal(doErr)
			}
			defer response.Body.Close() //nolint:errcheck // test cleanup

			if response.StatusCode != tc.want {
				t.Errorf("status = %d, want %d", response.StatusCode, tc.want)
			}
		})
	}
}

func TestSelfSignedCertificate(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.March, 14, 20, 30, 0, 0, time.UTC)

	certificate, certificateErr := selfSignedCertificate([]string{"localhost", " unifi-mock ", "", "127.0.0.1", "::1"}, now)
	if certificateErr != nil {
		t.Fatalf("selfSignedCertificate() error = %v", certificateErr)
	}

	leaf, parseErr := x509.ParseCertificate(certificate.Certificate[0])
	if parseErr != nil {
		t.Fatal(parseErr)
	}

	cases := []struct {
		name string
		host string
		want bool
	}{
		{name: "dns name", host: "localhost", want: true},
		{name: "trimmed dns name", host: "unifi-mock", want: true},
		{name: "ipv4", host: "127.0.0.1", want: true},
		{name: "ipv6", host: "::1", want: true},
		{name: "other host", host: "example.com", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := leaf.VerifyHostname(tc.host) == nil; got != tc.want {
				t.Errorf("valid for %q = %v, want %v", tc.host, got, tc.want)
			}
		})
	}

	if leaf.NotAfter.Before(now.Add(360*24*time.Hour)) || leaf.NotBefore.After(now) {
		t.Errorf("validity = %s to %s", leaf.NotBefore, leaf.NotAfter)
	}
}

func TestHelpNeverPrintsConfiguredKeys(t *testing.T) {
	t.Setenv(envAPIKey, "env-secret-full")
	t.Setenv(envReadOnlyAPIKey, "env-secret-readonly")

	var help bytes.Buffer

	if runErr := run(t.Context(), []string{"--help"}, &help); runErr != nil {
		t.Fatalf("run(--help) error = %v", runErr)
	}

	for _, secret := range []string{"env-secret-full", "env-secret-readonly"} {
		if strings.Contains(help.String(), secret) {
			t.Errorf("--help prints the key from the environment:\n%s", help.String())
		}
	}

	for _, want := range []string{envAPIKey, envReadOnlyAPIKey, "127.0.0.1:8443"} {
		if !strings.Contains(help.String(), want) {
			t.Errorf("--help does not mention %q:\n%s", want, help.String())
		}
	}
}

func TestKeyResolution(t *testing.T) {
	cases := []struct {
		name         string
		arguments    []string
		envKey       string
		envReadOnly  string
		wantKey      string
		wantReadOnly string
	}{
		{name: "nothing configured leaves the mock's defaults"},
		{name: "environment", envKey: "from-env", envReadOnly: "ro-env", wantKey: "from-env", wantReadOnly: "ro-env"},
		{name: "flags win over the environment", arguments: []string{"--api-key", "from-flag", "--readonly-api-key", "ro-flag"}, envKey: "from-env", envReadOnly: "ro-env", wantKey: "from-flag", wantReadOnly: "ro-flag"},
		{name: "a custom key alone configures no read-only key", arguments: []string{"--api-key", "own"}, wantKey: "own"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(envAPIKey, tc.envKey)
			t.Setenv(envReadOnlyAPIKey, tc.envReadOnly)

			parsed, parseErr := parse(tc.arguments, io.Discard)
			if parseErr != nil {
				t.Fatal(parseErr)
			}

			if parsed.apiKey != tc.wantKey || parsed.readOnlyAPIKey != tc.wantReadOnly || parsed.listen != "127.0.0.1:8443" {
				t.Errorf("parsed = %q / %q on %q", parsed.apiKey, parsed.readOnlyAPIKey, parsed.listen)
			}
		})
	}
}

func TestCustomKeyRetiresTheDemoReadOnlyKey(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		settings settings
		key      string
		want     int
	}{
		{name: "defaults accept the demo keys", key: mockcontroller.DefaultAPIKey, want: 200},
		{name: "defaults accept the demo read-only key", key: mockcontroller.DefaultReadOnlyAPIKey, want: 200},
		{name: "custom key", settings: settings{apiKey: "own"}, key: "own", want: 200},
		{name: "demo read-only key next to a custom key", settings: settings{apiKey: "own"}, key: mockcontroller.DefaultReadOnlyAPIKey, want: 401},
		{name: "demo full key next to a custom key", settings: settings{apiKey: "own"}, key: mockcontroller.DefaultAPIKey, want: 401},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(newHandler(tc.settings, slog.New(slog.DiscardHandler)))
			t.Cleanup(server.Close)

			request, requestErr := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+mockcontroller.PathPrefix+"/integration/v1/sites", nil)
			if requestErr != nil {
				t.Fatal(requestErr)
			}

			request.Header.Set("X-API-KEY", tc.key)

			response, doErr := server.Client().Do(request)
			if doErr != nil {
				t.Fatal(doErr)
			}
			defer response.Body.Close() //nolint:errcheck // test cleanup

			if response.StatusCode != tc.want {
				t.Errorf("status = %d, want %d", response.StatusCode, tc.want)
			}
		})
	}
}

func TestServerHasFullTimeouts(t *testing.T) {
	t.Parallel()

	server := newServer(settings{listen: "127.0.0.1:0"}, slog.New(slog.DiscardHandler))

	for name, timeout := range map[string]time.Duration{
		"read header": server.ReadHeaderTimeout, "read": server.ReadTimeout, "write": server.WriteTimeout, "idle": server.IdleTimeout,
	} {
		if timeout <= 0 {
			t.Errorf("the server has no %s timeout", name)
		}
	}
}

func TestSignInNeedsLoopbackOrOwnCredentials(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		settings settings
		user     string
		password string
		code     string
		want     int
	}{
		{name: "loopback with the demo credentials", settings: settings{listen: "127.0.0.1:8443"}, user: cloud.DemoUsername, password: cloud.DemoPassword, code: cloud.DemoOneTimeCode, want: 200},
		{name: "localhost", settings: settings{listen: "localhost:8443"}, user: cloud.DemoUsername, password: cloud.DemoPassword, code: cloud.DemoOneTimeCode, want: 200},
		{name: "ipv6 loopback", settings: settings{listen: "[::1]:8443"}, user: cloud.DemoUsername, password: cloud.DemoPassword, code: cloud.DemoOneTimeCode, want: 200},
		{name: "every interface with the demo credentials", settings: settings{listen: ":8443"}, user: cloud.DemoUsername, password: cloud.DemoPassword, code: cloud.DemoOneTimeCode, want: 403},
		{name: "a LAN address with the demo credentials", settings: settings{listen: "192.168.1.10:8443"}, user: cloud.DemoUsername, password: cloud.DemoPassword, code: cloud.DemoOneTimeCode, want: 403},
		{name: "a password alone is not enough", settings: settings{listen: ":8443", demoPassword: "own"}, user: cloud.DemoUsername, password: "own", code: cloud.DemoOneTimeCode, want: 403},
		{name: "every interface with own credentials", settings: settings{listen: ":8443", demoUser: "me@example.org", demoPassword: "own", demoCode: "654321"}, user: "me@example.org", password: "own", code: "654321", want: 200},
		{name: "own credentials retire the demo ones", settings: settings{listen: ":8443", demoPassword: "own", demoCode: "654321"}, user: cloud.DemoUsername, password: cloud.DemoPassword, code: cloud.DemoOneTimeCode, want: 401},
		{name: "own credentials with the wrong code", settings: settings{listen: "127.0.0.1:8443", demoPassword: "own", demoCode: "654321"}, user: cloud.DemoUsername, password: "own", code: cloud.DemoOneTimeCode, want: 401},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(newHandler(tc.settings, slog.New(slog.DiscardHandler)))
			t.Cleanup(server.Close)

			body := fmt.Sprintf(`{"user":%q,"password":%q,"token":%q}`, tc.user, tc.password, tc.code)

			request, requestErr := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+"/cloud/api/sso/v1/login", strings.NewReader(body))
			if requestErr != nil {
				t.Fatal(requestErr)
			}

			response, doErr := server.Client().Do(request)
			if doErr != nil {
				t.Fatal(doErr)
			}
			defer response.Body.Close() //nolint:errcheck // test cleanup

			if response.StatusCode != tc.want {
				t.Errorf("status = %d, want %d", response.StatusCode, tc.want)
			}

			if got := len(response.Cookies()) > 0; got != (tc.want == 200) {
				t.Errorf("session cookie set = %v for status %d", got, response.StatusCode)
			}

			// The API key keeps working whatever the sign-in does.
			sites, sitesErr := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/cloud/v1/hosts", nil)
			if sitesErr != nil {
				t.Fatal(sitesErr)
			}

			sites.Header.Set("X-API-KEY", mockcontroller.DefaultAPIKey)

			hosts, hostsErr := server.Client().Do(sites)
			if hostsErr != nil {
				t.Fatal(hostsErr)
			}
			defer hosts.Body.Close() //nolint:errcheck // test cleanup

			if hosts.StatusCode != 200 {
				t.Errorf("hosts with the API key = %d", hosts.StatusCode)
			}
		})
	}
}

func TestHelpNeverPrintsDemoCredentials(t *testing.T) {
	t.Setenv(envDemoUser, "secret-user@example.org")
	t.Setenv(envDemoPassword, "env-secret-password")
	t.Setenv(envDemoCode, "918273")

	var help bytes.Buffer

	if runErr := run(t.Context(), []string{"--help"}, &help); runErr != nil {
		t.Fatal(runErr)
	}

	// The public demo password happens to equal the flag's name, so only the
	// public code can be checked for absence.
	for _, secret := range []string{"secret-user@example.org", "env-secret-password", "918273", cloud.DemoOneTimeCode} {
		if strings.Contains(help.String(), secret) {
			t.Errorf("--help prints %q", secret)
		}
	}

	for _, want := range []string{"--demo-user", "-demo-password", "-demo-code", envDemoPassword, "loopback"} {
		if !strings.Contains(help.String(), strings.TrimPrefix(want, "-")) {
			t.Errorf("--help does not mention %q", want)
		}
	}

	parsed, parseErr := parse(nil, io.Discard)
	if parseErr != nil || parsed.demoUser != "secret-user@example.org" || parsed.demoPassword != "env-secret-password" || parsed.demoCode != "918273" {
		t.Errorf("environment credentials were not read: %+v, %v", parsed, parseErr)
	}
}

// lockedBuffer is a bytes.Buffer the server's goroutine and the test can
// use at the same time.
type lockedBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

// Write appends to the buffer.
func (locked *lockedBuffer) Write(data []byte) (int, error) {
	locked.mutex.Lock()
	defer locked.mutex.Unlock()

	return locked.buffer.Write(data)
}

// String returns what was written so far.
func (locked *lockedBuffer) String() string {
	locked.mutex.Lock()
	defer locked.mutex.Unlock()

	return locked.buffer.String()
}
