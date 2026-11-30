package support_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	cachemocks "github.com/spechtlabs/unifi-cli/pkg/cache/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	clientmocks "github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	configmocks "github.com/spechtlabs/unifi-cli/pkg/config/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	credentialmocks "github.com/spechtlabs/unifi-cli/pkg/credential/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// cachedApp is an application on fakes with a cache, and a command on it.
type cachedApp struct {
	application *app.App
	cache       *cachemocks.Store
	client      *clientmocks.Client
	queries     int
}

func newCachedApp(t *testing.T) *cachedApp {
	t.Helper()

	file := config.Default()
	file.CurrentContext = "home"
	file.SetAccount(config.Account{Name: "local", Type: config.AccountLocal})
	file.SetController(config.Controller{Name: "udm", Address: "https://unifi.test"})
	file.SetContext(config.Context{Name: "home", Account: "local", Controller: "udm", Site: "Default"})
	file.SetContext(config.Context{Name: "lake", Account: "local", Controller: "udm", Site: "Lake House"})

	created := &cachedApp{cache: cachemocks.NewStore(), client: clientmocks.NewClient()}
	created.client.SitesResult = []api.Site{{ID: "site-1", Name: "Default"}, {ID: "site-2", Name: "Lake House"}}

	credentials := credentialmocks.NewStore("memory")
	credentials.Seed("local", credential.Secret{APIKey: "key"})

	created.application = app.New(
		app.WithPaths(config.Paths{LogFile: "/state/unifi.log"}),
		app.WithEnvironment(func(string) (string, bool) { return "", false }),
		app.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))),
		app.WithConfigStore(configmocks.NewStore(file)),
		app.WithCredentials(credentials),
		app.WithCache(created.cache),
		app.WithThemes(fstest.MapFS{}),
		app.WithClientFactory(func(app.Connection) unifi.Client { return created.client }),
		app.WithTerminalQuery(func() (bool, bool) {
			created.queries++

			return false, true
		}),
	)
	t.Cleanup(func() { created.application.Close(context.Background()) })

	return created
}

// scope begins a scope for a command line of global flags.
func (created *cachedApp) scope(t *testing.T, flags ...string) *support.Scope {
	t.Helper()

	cmd := &cobra.Command{Use: "unifi"}
	support.AddGlobalFlags(cmd)
	cmd.SetContext(t.Context())
	cmd.SetIn(strings.NewReader(""))
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	if parseErr := cmd.ParseFlags(flags); parseErr != nil {
		t.Fatalf("parse %v: %v", flags, parseErr)
	}

	scope, scopeErr := support.Begin(cmd, created.application)
	if scopeErr != nil {
		t.Fatalf("Begin: %v", scopeErr)
	}

	return scope
}

// overview is what a live view might remember.
type overview struct {
	Clients int      `json:"clients"`
	Devices []string `json:"devices"`
}

func TestSnapshots(t *testing.T) {
	t.Parallel()

	created := newCachedApp(t)
	scope := created.scope(t)

	home, homeErr := scope.Session()
	if homeErr != nil {
		t.Fatalf("Session: %v", homeErr)
	}

	lake, lakeErr := created.application.Session(t.Context(), app.Selection{Context: "lake"})
	if lakeErr != nil {
		t.Fatalf("Session: %v", lakeErr)
	}

	var got overview
	if scope.LoadSnapshot(home, "dashboard", &got) {
		t.Fatalf("there was a snapshot before one was stored")
	}

	scope.StoreSnapshot(home, "dashboard", overview{Clients: 42, Devices: []string{"gateway", "switch"}})
	scope.StoreSnapshot(lake, "dashboard", overview{Clients: 3})
	scope.StoreSnapshot(home, "topology", overview{Clients: 7})

	cases := []struct {
		name        string
		session     app.Session
		view        string
		wantClients int
		wantFound   bool
	}{
		{name: "the view's own snapshot", session: home, view: "dashboard", wantClients: 42, wantFound: true},
		{name: "another site has its own", session: lake, view: "dashboard", wantClients: 3, wantFound: true},
		{name: "another view has its own", session: home, view: "topology", wantClients: 7, wantFound: true},
		{name: "a view that stored nothing", session: lake, view: "topology"},
	}

	for _, tc := range cases {
		loaded := overview{}
		if found := scope.LoadSnapshot(tc.session, tc.view, &loaded); found != tc.wantFound || loaded.Clients != tc.wantClients {
			t.Errorf("%s: found %t with %d clients, want %t with %d", tc.name, found, loaded.Clients, tc.wantFound, tc.wantClients)
		}
	}

	// A snapshot with a secret in it is refused, and the view carries on.
	scope.StoreSnapshot(home, "wifi", map[string]any{"name": "Home", "x_passphrase": "hunter2"})

	var leaked map[string]any
	if scope.LoadSnapshot(home, "wifi", &leaked) {
		t.Errorf("a snapshot with a passphrase was stored: %v", leaked)
	}

	// A snapshot of another shape is not there.
	var wrong []string
	if scope.LoadSnapshot(home, "dashboard", &wrong) {
		t.Errorf("a snapshot was decoded into another type: %v", wrong)
	}

	// --no-cache neither loads nor stores.
	uncached := newCachedApp(t)
	uncachedScope := uncached.scope(t, "--no-cache")

	session, _ := uncachedScope.Session()
	uncachedScope.StoreSnapshot(session, "dashboard", overview{Clients: 1})

	if uncachedScope.LoadSnapshot(session, "dashboard", &got) || uncached.cache.Len() != 0 {
		t.Errorf("--no-cache used the cache: %d entries", uncached.cache.Len())
	}
}

func TestBeginOnlyDetectsTheBackgroundForATerminal(t *testing.T) {
	t.Parallel()

	// The command's streams are buffers, not a terminal: the terminal is
	// not asked, and the scheme is the dark default.
	created := newCachedApp(t)

	scope := created.scope(t)
	if created.queries != 0 || scope.Theme.Scheme != theme.Dark {
		t.Errorf("the terminal was asked %d times for piped output; scheme %q", created.queries, scope.Theme.Scheme)
	}

	if !scope.SchemeIsAuto() {
		t.Errorf("SchemeIsAuto = false without a flag or preference")
	}

	if created.scope(t, "--color-scheme", "light").SchemeIsAuto() {
		t.Errorf("SchemeIsAuto = true with --color-scheme light")
	}
}

func TestThemeForBackground(t *testing.T) {
	t.Parallel()

	created := newCachedApp(t)
	scope := created.scope(t, "--theme", "nord")

	light := scope.ThemeForBackground(false)
	if light.Scheme != theme.Light || light.Name != scope.Theme.Name {
		t.Errorf("light variant = %q %q, want the light variant of %q", light.Name, light.Scheme, scope.Theme.Name)
	}

	if dark := scope.ThemeForBackground(true); dark.Scheme != theme.Dark || dark.Name != scope.Theme.Name {
		t.Errorf("dark variant = %q %q", dark.Name, dark.Scheme)
	}

	if created.queries != 0 {
		t.Errorf("switching the variant asked the terminal")
	}
}

func TestDisplayErrorInvalidatesAStaleCache(t *testing.T) {
	t.Parallel()

	status := func(code int) error {
		return humane.Wrap(&transport.StatusError{StatusCode: code, Method: http.MethodGet, Path: "/x"}, "The controller refused.", "Try again.")
	}

	cases := []struct {
		name        string
		err         error
		wantCleared bool
	}{
		{name: "a rejected key", err: status(http.StatusUnauthorized), wantCleared: true},
		{name: "something the controller no longer knows", err: status(http.StatusNotFound), wantCleared: true},
		{name: "a server error says nothing about the cache", err: status(http.StatusInternalServerError)},
		{name: "a usage mistake says nothing about the cache", err: humane.New("No such client.", "List them.")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			created := newCachedApp(t)
			ctx := t.Context()

			_ = created.cache.Set(ctx, app.CacheSites, "k", []string{"x"}, time.Hour)
			_ = created.cache.Set(ctx, app.CacheCompletion, "k", []string{"x"}, time.Hour)
			_ = created.cache.Set(ctx, app.CacheTerminal, "k", true, time.Hour)

			var stderr bytes.Buffer
			if code := support.DisplayError(ctx, &stderr, created.application, nil, tc.err); code != support.ExitError {
				t.Fatalf("exit code %d", code)
			}

			wantLeft := 3
			if tc.wantCleared {
				// The terminal's background stays.
				wantLeft = 1
			}

			if created.cache.Len() != wantLeft {
				t.Errorf("%d cache entries left, want %d", created.cache.Len(), wantLeft)
			}
		})
	}
}

func TestDisplayErrorLogsTheFailedRequest(t *testing.T) {
	t.Parallel()

	var log bytes.Buffer

	application := app.New(
		app.WithPaths(config.Paths{LogFile: "/state/unifi.log"}),
		app.WithEnvironment(func(string) (string, bool) { return "", false }),
		app.WithLogger(slog.New(slog.NewJSONHandler(&log, nil))),
		app.WithConfigStore(configmocks.NewStore(config.Default())),
		app.WithThemes(fstest.MapFS{}),
	)
	t.Cleanup(func() { application.Close(context.Background()) })

	failure := humane.Wrap(
		humane.Wrap(&transport.StatusError{StatusCode: http.StatusBadGateway, Method: "GET", Path: "/v1/sites", Message: "upstream is restarting"},
			"The controller failed to handle the request.", "Try again."),
		"The sites could not be listed.", "Check the context.")

	var stderr bytes.Buffer
	if code := support.DisplayError(t.Context(), &stderr, application, nil, failure); code != support.ExitError {
		t.Fatalf("exit code %d", code)
	}

	for _, want := range []string{
		`"level":"ERROR"`, `"method":"GET"`, `"path":"/v1/sites"`, `"status":502`, `"controllerMessage":"upstream is restarting"`,
		"The sites could not be listed.", "The controller failed to handle the request.",
	} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("the log lacks %s:\n%s", want, log.String())
		}
	}

	// The screen points at the log, and shows what the controller said.
	if !strings.Contains(stderr.String(), "/state/unifi.log") || !strings.Contains(stderr.String(), "upstream is restarting") {
		t.Errorf("stderr:\n%s", stderr.String())
	}
}
