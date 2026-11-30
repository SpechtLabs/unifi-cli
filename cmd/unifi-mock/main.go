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
	healthPath = "/healthz"
	// defaultListen binds the loopback interface only: a demo server with
	// well-known keys should not be reachable from the network by accident.
	defaultListen = "127.0.0.1:8443"

	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 60 * time.Second
	idleTimeout       = 120 * time.Second
	shutdownTimeout   = 10 * time.Second
	healthTimeout     = 3 * time.Second

	envAPIKey         = "UNIFI_MOCK_API_KEY"
	envReadOnlyAPIKey = "UNIFI_MOCK_READONLY_API_KEY"
	envDemoUser       = "UNIFI_MOCK_DEMO_USER"
	envDemoPassword   = "UNIFI_MOCK_DEMO_PASSWORD"
	envDemoCode       = "UNIFI_MOCK_DEMO_CODE"
)

// settings is the parsed command line.
type settings struct {
	listen         string
	apiKey         string
	readOnlyAPIKey string
	demoUser       string
	demoPassword   string
	demoCode       string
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
	flags.StringVar(&parsed.listen, "listen", defaultListen,
		"address to listen on; the default is reachable from this machine only, use :8443 to listen on every interface")

	// The keys' defaults are resolved after parsing, so that --help never
	// prints a key that was configured through the environment.
	flags.StringVar(&parsed.apiKey, "api-key", "",
		"API key with full access (default: $"+envAPIKey+", else "+mockcontroller.DefaultAPIKey+")")
	flags.StringVar(&parsed.readOnlyAPIKey, "readonly-api-key", "",
		"API key that may only read (default: $"+envReadOnlyAPIKey+"; without it, "+mockcontroller.DefaultReadOnlyAPIKey+
			" is accepted only while the full-access key is the default)")
	flags.StringVar(&parsed.demoUser, "demo-user", "",
		"e-mail address of the fake UI account under /cloud (default: $"+envDemoUser+", else "+cloud.DemoUsername+")")
	flags.StringVar(&parsed.demoPassword, "demo-password", "",
		"password of the fake UI account (default: $"+envDemoPassword+", else the public demo password)")
	flags.StringVar(&parsed.demoCode, "demo-code", "",
		"one-time code of the fake UI account (default: $"+envDemoCode+", else the public demo code). "+
			"The public demo credentials let anyone who reaches the server sign in and create API keys, "+
			"so sign-in under /cloud is refused unless --listen is a loopback address or a password and a code are configured")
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

	// Empty keys fall through to the mock's own defaults.
	if parsed.apiKey == "" {
		parsed.apiKey = os.Getenv(envAPIKey)
	}

	if parsed.readOnlyAPIKey == "" {
		parsed.readOnlyAPIKey = os.Getenv(envReadOnlyAPIKey)
	}

	if parsed.demoUser == "" {
		parsed.demoUser = os.Getenv(envDemoUser)
	}

	if parsed.demoPassword == "" {
		parsed.demoPassword = os.Getenv(envDemoPassword)
	}

	if parsed.demoCode == "" {
		parsed.demoCode = os.Getenv(envDemoCode)
	}

	return parsed, nil
}

// newServer returns the HTTP server with every timeout set, so that a slow
// or stalled peer cannot hold a connection open forever.
func newServer(parsed settings, logger *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              parsed.listen,
		Handler:           newHandler(parsed, logger),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}

// serve runs the HTTP server until ctx ends, then shuts it down gracefully.
func serve(ctx context.Context, parsed settings, stderr io.Writer) error {
	logger := slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: logLevel(parsed.logLevel)}))

	server := newServer(parsed, logger)
	server.BaseContext = func(net.Listener) context.Context { return context.WithoutCancel(ctx) }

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

// signInAllowed reports whether the fake cloud may accept sign-ins. With the
// public demo credentials anyone who reaches the server could sign in and
// create an API key, so that is only allowed where nobody else can reach
// it, or once a password and a one-time code of its own are configured.
func (parsed settings) signInAllowed() bool {
	if parsed.demoPassword != "" && parsed.demoCode != "" {
		return true
	}

	host, _, splitErr := net.SplitHostPort(parsed.listen)
	if splitErr != nil {
		return false
	}

	if host == "localhost" {
		return true
	}

	address := net.ParseIP(host)

	return address != nil && address.IsLoopback()
}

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
		cloud.WithDemoCredentials(parsed.demoUser, parsed.demoPassword, parsed.demoCode),
	}
	if parsed.deterministic {
		cloudOptions = append(cloudOptions, cloud.WithClock(mockcontroller.DemoTime))
	}

	if !parsed.signInAllowed() {
		logger.Warn("sign-in under /cloud is disabled: the server listens beyond loopback with the public demo credentials",
			"listen", parsed.listen, "enable", "set --demo-password and --demo-code, or listen on 127.0.0.1")

		cloudOptions = append(cloudOptions, cloud.WithSignInDisabled())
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
