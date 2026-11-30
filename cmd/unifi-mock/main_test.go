package main

import (
	"bytes"
	"context"
	"crypto/x509"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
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

			address := freeAddress(t)
			flags := append([]string{"--listen", address, "--deterministic"}, tc.flags...)
			ctx, cancel := context.WithCancel(t.Context())
			finished := make(chan error, 1)

			var logs bytes.Buffer

			go func() { finished <- run(ctx, flags, &logs) }()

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
