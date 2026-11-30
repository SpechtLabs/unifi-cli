// Command unifi-mock serves the mock UniFi Network controller of unifi-cli:
// a stateful fake of a UniFi OS console with a hand-crafted home-lab data
// set, for demos, documentation and end-to-end tests.
//
//	unifi-mock --listen :8443 --deterministic
//	curl -k -H 'X-API-KEY: demo-api-key' https://localhost:8443/proxy/network/integration/v1/sites
//
// Like a real console it serves HTTPS with a self-signed certificate, which
// is generated in memory at startup. Pass --tls=false for plain HTTP.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller/cloud"
)

const (
	healthPath        = "/healthz"
	readHeaderTimeout = 10 * time.Second
	shutdownTimeout   = 10 * time.Second
	healthTimeout     = 3 * time.Second

	envAPIKey         = "UNIFI_MOCK_API_KEY"
	envReadOnlyAPIKey = "UNIFI_MOCK_READONLY_API_KEY"
)

// settings is the parsed command line.
type settings struct {
	listen         string
	apiKey         string
	readOnlyAPIKey string
	tls            bool
	tlsHosts       string
	deterministic  bool
	latency        time.Duration
	healthcheck    bool
	logLevel       string
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	runErr := run(ctx, os.Args[1:], os.Stderr)

	stop()

	if runErr != nil {
		fmt.Fprintln(os.Stderr, "unifi-mock:", runErr)
		os.Exit(1)
	}
}

// run parses the arguments and serves until ctx ends.
func run(ctx context.Context, arguments []string, stderr io.Writer) error {
	parsed, parseErr := parse(arguments, stderr)
	if errors.Is(parseErr, flag.ErrHelp) {
		return nil
	}

	if parseErr != nil {
		return parseErr
	}

	if parsed.healthcheck {
		return checkHealth(ctx, parsed)
	}

	return serve(ctx, parsed, stderr)
}

func parse(arguments []string, stderr io.Writer) (settings, error) {
	parsed := settings{}

	flags := flag.NewFlagSet("unifi-mock", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&parsed.listen, "listen", ":8443", "address to listen on")
	flags.StringVar(&parsed.apiKey, "api-key", envOr(envAPIKey, mockcontroller.DefaultAPIKey),
		"API key with full access (or set "+envAPIKey+")")
	flags.StringVar(&parsed.readOnlyAPIKey, "readonly-api-key", envOr(envReadOnlyAPIKey, mockcontroller.DefaultReadOnlyAPIKey),
		"API key that may only read (or set "+envReadOnlyAPIKey+")")
	flags.BoolVar(&parsed.tls, "tls", true, "serve HTTPS with a self-signed certificate, like a real console")
	flags.StringVar(&parsed.tlsHosts, "tls-hosts", "localhost,127.0.0.1,::1,unifi-mock",
		"comma-separated host names and IP addresses the self-signed certificate is valid for")
	flags.BoolVar(&parsed.deterministic, "deterministic", false,
		"freeze the clock at "+mockcontroller.DemoTime().Format(time.RFC3339)+" so every response is reproducible")
	flags.DurationVar(&parsed.latency, "latency", 0, "delay added to every response, for example 150ms")
	flags.BoolVar(&parsed.healthcheck, "healthcheck", false, "probe a running instance on --listen and exit")
	flags.StringVar(&parsed.logLevel, "log-level", "info", "log level: debug, info, warn or error")

	if parseErr := flags.Parse(arguments); parseErr != nil {
		return settings{}, parseErr
	}

	return parsed, nil
}

// serve runs the HTTP server until ctx ends, then shuts it down gracefully.
func serve(ctx context.Context, parsed settings, stderr io.Writer) error {
	logger := slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: logLevel(parsed.logLevel)}))

	server := &http.Server{
		Addr:              parsed.listen,
		Handler:           newHandler(parsed, logger),
		ReadHeaderTimeout: readHeaderTimeout,
		BaseContext:       func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}

	if parsed.tls {
		certificate, certificateErr := selfSignedCertificate(strings.Split(parsed.tlsHosts, ","), time.Now())
		if certificateErr != nil {
			return fmt.Errorf("generating the self-signed certificate: %w", certificateErr)
		}

		server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{certificate}}
	}

	// When ctx ends (SIGINT, SIGTERM) the server stops accepting connections
	// and lets requests in flight finish.
	shutdown := make(chan error, 1)
	stopWatching := context.AfterFunc(ctx, func() {
		logger.InfoContext(ctx, "shutting down")

		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()

		shutdown <- server.Shutdown(shutdownCtx)
	})

	logger.InfoContext(ctx, "mock controller listening",
		"listen", parsed.listen, "tls", parsed.tls, "deterministic", parsed.deterministic,
		"version", mockcontroller.ApplicationVersion)

	var listenErr error
	if parsed.tls {
		listenErr = server.ListenAndServeTLS("", "")
	} else {
		listenErr = server.ListenAndServe()
	}

	if stopWatching() || !errors.Is(listenErr, http.ErrServerClosed) {
		return listenErr
	}

	if shutdownErr := <-shutdown; shutdownErr != nil {
		return fmt.Errorf("shutting down: %w", shutdownErr)
	}

	return nil
}

// demoMaxAPIKeys is how many API keys the fake UI account may hold.
const demoMaxAPIKeys = 10000

// cloudPath is where the fake cloud is mounted.
const cloudPath = "/cloud"

// newHandler assembles everything the binary serves.
func newHandler(parsed settings, logger *slog.Logger) http.Handler {
	setters := []mockcontroller.Option{
		mockcontroller.WithAPIKey(parsed.apiKey),
		mockcontroller.WithReadOnlyAPIKey(parsed.readOnlyAPIKey),
		mockcontroller.WithLogger(logger),
		mockcontroller.WithLatency(parsed.latency),
	}

	if parsed.deterministic {
		setters = append(setters, mockcontroller.WithDeterministic())
	}

	network := mockcontroller.New(setters...)

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+healthPath, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"status":"ok"}` + "\n"))
	})

	// The fake cloud (Site Manager and UI account sign-in) lives under
	// /cloud; its connector forwards to the Network application below. Point
	// `unifi login --cloud-address https://<host>/cloud` at it.
	cloudOptions := []cloud.Option{
		cloud.WithAPIKey(parsed.apiKey),
		cloud.WithLogger(logger),
		// A long-running demo sees many sign-ins; the real account limit
		// would stop them after a handful.
		cloud.WithMaxAPIKeys(demoMaxAPIKeys),
	}
	if parsed.deterministic {
		cloudOptions = append(cloudOptions, cloud.WithClock(mockcontroller.DemoTime))
	}

	mux.Handle(cloudPath+"/", http.StripPrefix(cloudPath, cloud.New(network, cloudOptions...)))

	mux.Handle("/", network)

	return mux
}

// checkHealth probes a running instance; it is the container health check,
// because the distroless image has no shell or curl.
func checkHealth(ctx context.Context, parsed settings) error {
	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()

	scheme := "http"
	if parsed.tls {
		scheme = "https"
	}

	_, port, splitErr := net.SplitHostPort(parsed.listen)
	if splitErr != nil {
		return fmt.Errorf("reading --listen: %w", splitErr)
	}

	target := scheme + "://" + net.JoinHostPort("127.0.0.1", port) + healthPath

	request, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if requestErr != nil {
		return fmt.Errorf("building the health request: %w", requestErr)
	}

	// The probe targets this process's own self-signed certificate on
	// loopback, so there is nothing to verify it against.
	client := &http.Client{
		Timeout:   healthTimeout,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}

	response, doErr := client.Do(request)
	if doErr != nil {
		return fmt.Errorf("probing %s: %w", target, doErr)
	}
	defer response.Body.Close() //nolint:errcheck // nothing useful to do when closing a response body fails

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("probing %s: status %d", target, response.StatusCode)
	}

	return nil
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}

	return fallback
}

func logLevel(name string) slog.Level {
	switch strings.ToLower(name) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
