package app_test

import (
	"context"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/cache"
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

// world is an application on fakes, with what the tests count.
type world struct {
	application *app.App
	client      *clientmocks.Client
	credentials *credentialmocks.Store
	cache       *cachemocks.Store
	config      *configmocks.Store
	environment map[string]string

	mu      sync.Mutex
	queries int
}

// terminal describes how the fake terminal answers.
type terminal struct {
	dark, answered bool
	delay          time.Duration
}

func newWorld(t *testing.T, answer terminal, extra ...app.Option) *world {
	t.Helper()

	file := config.Default()
	file.CurrentContext = "home"
	file.SetAccount(config.Account{Name: "local", Type: config.AccountLocal})
	file.SetController(config.Controller{Name: "udm", Address: "https://unifi.test"})
	file.SetContext(config.Context{Name: "home", Account: "local", Controller: "udm", Site: "Default"})
	file.SetContext(config.Context{Name: "lake", Account: "local", Controller: "udm", Site: "Lake House"})

	created := &world{
		client:      clientmocks.NewClient(),
		credentials: credentialmocks.NewStore("memory"),
		cache:       cachemocks.NewStore(),
		config:      configmocks.NewStore(file),
		environment: map[string]string{"TERM": "xterm-256color", "TERM_PROGRAM": "test"},
	}

	created.client.SitesResult = []api.Site{{ID: "site-1", Name: "Default", InternalReference: "default"}, {ID: "site-2", Name: "Lake House", InternalReference: "lake"}}
	created.credentials.Seed("local", credential.Secret{APIKey: "key"})

	options := append([]app.Option{
		app.WithPaths(config.Paths{LogFile: filepath.Join(t.TempDir(), "state", "unifi.log")}),
		app.WithEnvironment(func(key string) (string, bool) {
			value, set := created.environment[key]

			return value, set
		}),
		app.WithConfigStore(created.config),
		app.WithCredentials(created.credentials),
		app.WithCache(created.cache),
		app.WithThemes(fstest.MapFS{}),
		app.WithClientFactory(func(app.Connection) unifi.Client { return created.client }),
		app.WithTerminalQuery(func() (bool, bool) {
			created.mu.Lock()
			created.queries++
			created.mu.Unlock()

			time.Sleep(answer.delay)

			return answer.dark, answer.answered
		}),
	}, extra...)

	created.application = app.New(options...)
	t.Cleanup(func() { created.application.Close(context.Background()) })

	return created
}

func (world *world) asked() int {
	world.mu.Lock()
	defer world.mu.Unlock()

	return world.queries
}

// calls counts the calls of one method on the mock client.
func (world *world) calls(method string) int {
	count := 0

	for _, call := range world.client.Calls() {
		if call.Method == method {
			count++
		}
	}

	return count
}

func TestSchemeResolution(t *testing.T) {
	t.Parallel()

	onTerminal := app.ThemeSelection{Terminal: true}

	cases := []struct {
		name        string
		terminal    terminal
		environment map[string]string
		preference  config.ColorScheme
		selection   app.ThemeSelection
		want        theme.Scheme
		wantQueries int
	}{
		{name: "a terminal that answers light", terminal: terminal{answered: true}, selection: onTerminal, want: theme.Light, wantQueries: 1},
		{name: "a terminal that answers dark", terminal: terminal{dark: true, answered: true}, selection: onTerminal, want: theme.Dark, wantQueries: 1},
		{name: "a terminal that does not answer is dark", terminal: terminal{}, selection: onTerminal, want: theme.Dark, wantQueries: 1},
		{name: "output that is not a terminal is dark and nothing is asked", terminal: terminal{answered: true}, selection: app.ThemeSelection{}, want: theme.Dark},
		{name: "the flag decides and nothing is asked", terminal: terminal{dark: true, answered: true}, selection: app.ThemeSelection{Scheme: "light", Terminal: true}, want: theme.Light},
		{name: "the preference decides and nothing is asked", terminal: terminal{answered: true}, preference: config.SchemeDark, selection: onTerminal, want: theme.Dark},
		{name: "the flag wins over the preference", terminal: terminal{}, preference: config.SchemeDark, selection: app.ThemeSelection{Scheme: "light", Terminal: true}, want: theme.Light},
		{name: "the flag auto defers to the preference", terminal: terminal{dark: true, answered: true}, preference: config.SchemeLight, selection: app.ThemeSelection{Scheme: "auto", Terminal: true}, want: theme.Light},
		{name: "the environment answers before the terminal is asked", terminal: terminal{dark: true, answered: true}, environment: map[string]string{"COLORFGBG": "0;15"}, selection: onTerminal, want: theme.Light},
		{name: "inside tmux the terminal is not asked", terminal: terminal{answered: true}, environment: map[string]string{"TMUX": "/tmp/tmux-1/default,1,0"}, selection: onTerminal, want: theme.Dark},
		{name: "inside tmux the environment still counts", terminal: terminal{dark: true, answered: true}, environment: map[string]string{"TMUX": "x", "COLORFGBG": "0;15"}, selection: onTerminal, want: theme.Light},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			world := newWorld(t, tc.terminal)
			maps.Copy(world.environment, tc.environment)

			if tc.preference != "" {
				world.config.File.Preferences.ColorScheme = tc.preference
			}

			for range 3 {
				resolved, themeErr := world.application.Theme(t.Context(), tc.selection)
				if themeErr != nil || resolved.Scheme != tc.want {
					t.Fatalf("Theme = scheme %q, %v; want %q", resolved.Scheme, themeErr, tc.want)
				}
			}

			// However often the theme is resolved, the terminal is asked once.
			if world.asked() != tc.wantQueries {
				t.Errorf("the terminal was asked %d times, want %d", world.asked(), tc.wantQueries)
			}
		})
	}
}

func TestSchemeIsRememberedPerTerminal(t *testing.T) {
	t.Parallel()

	shared := cachemocks.NewStore()
	now := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	shared.Clock = func() time.Time { return now }

	resolve := func(t *testing.T, answer terminal, environment map[string]string) (theme.Scheme, int) {
		t.Helper()

		world := newWorld(t, answer, app.WithCache(shared))
		maps.Copy(world.environment, environment)

		resolved, _ := world.application.Theme(t.Context(), app.ThemeSelection{Terminal: true})

		return resolved.Scheme, world.asked()
	}

	// The first process asks; the terminal is light.
	if scheme, asked := resolve(t, terminal{answered: true}, nil); scheme != theme.Light || asked != 1 {
		t.Fatalf("first run: scheme %q after %d questions", scheme, asked)
	}

	// The next process in the same terminal does not ask, whatever the
	// terminal would say now.
	if scheme, asked := resolve(t, terminal{dark: true, answered: true}, nil); scheme != theme.Light || asked != 0 {
		t.Errorf("second run: scheme %q after %d questions, want the remembered light without asking", scheme, asked)
	}

	// Another terminal is another question.
	if scheme, asked := resolve(t, terminal{dark: true, answered: true}, map[string]string{"TERM_PROGRAM": "other"}); scheme != theme.Dark || asked != 1 {
		t.Errorf("other terminal: scheme %q after %d questions", scheme, asked)
	}

	// A terminal that does not answer is remembered as well: it is dark and
	// is not asked again.
	silent := map[string]string{"TERM_PROGRAM": "silent"}
	if scheme, asked := resolve(t, terminal{}, silent); scheme != theme.Dark || asked != 1 {
		t.Errorf("silent terminal: scheme %q after %d questions", scheme, asked)
	}

	if scheme, asked := resolve(t, terminal{answered: true}, silent); scheme != theme.Dark || asked != 0 {
		t.Errorf("silent terminal again: scheme %q after %d questions, want dark without asking", scheme, asked)
	}

	// After a day the terminal is asked again.
	now = now.Add(app.TerminalTTL)

	if scheme, asked := resolve(t, terminal{dark: true, answered: true}, nil); scheme != theme.Dark || asked != 1 {
		t.Errorf("a day later: scheme %q after %d questions", scheme, asked)
	}

	// With the cache off every process asks.
	for range 2 {
		world := newWorld(t, terminal{answered: true}, app.WithCache(shared))
		world.application.DisableCache()

		if resolved, _ := world.application.Theme(t.Context(), app.ThemeSelection{Terminal: true}); resolved.Scheme != theme.Light || world.asked() != 1 {
			t.Errorf("without the cache: scheme %q after %d questions", resolved.Scheme, world.asked())
		}
	}
}

// TestSchemeNeverCostsPerceptibleTime is the regression test for commands
// that took seconds to start: resolving the theme on a terminal that does
// not answer must cost the query's budget once and nothing afterwards, and
// must cost nothing at all where no detection is called for.
func TestSchemeNeverCostsPerceptibleTime(t *testing.T) {
	t.Parallel()

	// A terminal that never answers costs the whole budget of the real
	// query. The fake stands in for it with the same delay.
	const budget = 100 * time.Millisecond

	silent := terminal{delay: budget}

	measure := func(t *testing.T, world *world, selection app.ThemeSelection) time.Duration {
		t.Helper()

		started := time.Now()

		if _, themeErr := world.application.Theme(t.Context(), selection); themeErr != nil {
			t.Fatalf("Theme: %v", themeErr)
		}

		return time.Since(started)
	}

	t.Run("the first command pays the budget once, later ones nothing", func(t *testing.T) {
		t.Parallel()

		shared := cachemocks.NewStore()
		first := newWorld(t, silent, app.WithCache(shared))

		if elapsed := measure(t, first, app.ThemeSelection{Terminal: true}); elapsed > budget+50*time.Millisecond {
			t.Errorf("the first resolution took %s, want about the budget of %s", elapsed, budget)
		}

		if elapsed := measure(t, first, app.ThemeSelection{Terminal: true}); elapsed > budget/2 {
			t.Errorf("the second resolution in the same process took %s", elapsed)
		}

		second := newWorld(t, silent, app.WithCache(shared))

		if elapsed := measure(t, second, app.ThemeSelection{Terminal: true}); elapsed > budget/2 || second.asked() != 0 {
			t.Errorf("the next process took %s and asked %d times, want no question and no wait", elapsed, second.asked())
		}
	})

	free := []struct {
		name      string
		prepare   func(world *world)
		selection app.ThemeSelection
	}{
		{name: "output that is not a terminal", selection: app.ThemeSelection{}},
		{name: "an explicit flag", selection: app.ThemeSelection{Scheme: "dark", Terminal: true}},
		{name: "an explicit preference", prepare: func(world *world) { world.config.File.Preferences.ColorScheme = config.SchemeLight }, selection: app.ThemeSelection{Terminal: true}},
		{name: "tmux", prepare: func(world *world) { world.environment["TMUX"] = "x" }, selection: app.ThemeSelection{Terminal: true}},
		{name: "COLORFGBG", prepare: func(world *world) { world.environment["COLORFGBG"] = "15;0" }, selection: app.ThemeSelection{Terminal: true}},
	}

	for _, tc := range free {
		t.Run(tc.name+" costs nothing", func(t *testing.T) {
			t.Parallel()

			world := newWorld(t, silent)
			if tc.prepare != nil {
				tc.prepare(world)
			}

			// Half the query's budget is far more than resolving takes and
			// still proves that no query ran, also on a loaded machine.
			if elapsed := measure(t, world, tc.selection); elapsed > budget/2 || world.asked() != 0 {
				t.Errorf("took %s and asked the terminal %d times, want neither", elapsed, world.asked())
			}
		})
	}
}

func TestSchemeIsAuto(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		flag       string
		preference config.ColorScheme
		want       bool
	}{
		{name: "nothing set", want: true},
		{name: "flag auto", flag: "auto", want: true},
		{name: "flag dark", flag: "dark"},
		{name: "preference light", preference: config.SchemeLight},
		{name: "flag auto with a fixed preference", flag: "auto", preference: config.SchemeDark},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			world := newWorld(t, terminal{})
			if tc.preference != "" {
				world.config.File.Preferences.ColorScheme = tc.preference
			}

			if got := world.application.SchemeIsAuto(t.Context(), tc.flag); got != tc.want {
				t.Errorf("SchemeIsAuto = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestSessionUsesCachedSites(t *testing.T) {
	t.Parallel()

	t.Run("the second session asks the controller for nothing", func(t *testing.T) {
		t.Parallel()

		world := newWorld(t, terminal{})

		for round := range 3 {
			session, sessionErr := world.application.Session(t.Context(), app.Selection{})
			if sessionErr != nil || session.Site.ID != "site-1" || len(session.Sites) != 2 {
				t.Fatalf("round %d: session %+v, %v", round, session.Site, sessionErr)
			}
		}

		if got := world.calls(clientmocks.MethodSites); got != 1 {
			t.Errorf("the sites were listed %d times, want once", got)
		}
	})

	t.Run("contexts of one controller share the list", func(t *testing.T) {
		t.Parallel()

		world := newWorld(t, terminal{})

		_, _ = world.application.Session(t.Context(), app.Selection{})

		session, sessionErr := world.application.Session(t.Context(), app.Selection{Context: "lake"})
		if sessionErr != nil || session.Site.ID != "site-2" || world.calls(clientmocks.MethodSites) != 1 {
			t.Errorf("site %+v, %v, after %d listings", session.Site, sessionErr, world.calls(clientmocks.MethodSites))
		}
	})

	t.Run("a site that is not in the cached list is looked for on the controller", func(t *testing.T) {
		t.Parallel()

		world := newWorld(t, terminal{})

		_, _ = world.application.Session(t.Context(), app.Selection{})

		world.client.SitesResult = append(world.client.SitesResult, api.Site{ID: "site-3", Name: "Attic"})

		session, sessionErr := world.application.Session(t.Context(), app.Selection{Site: "Attic"})
		if sessionErr != nil || session.Site.ID != "site-3" || world.calls(clientmocks.MethodSites) != 2 {
			t.Fatalf("site %+v, %v, after %d listings", session.Site, sessionErr, world.calls(clientmocks.MethodSites))
		}

		// A site that exists nowhere still fails, with one more listing.
		if _, missingErr := world.application.Session(t.Context(), app.Selection{Site: "Cellar"}); missingErr == nil || world.calls(clientmocks.MethodSites) != 3 {
			t.Errorf("error %v after %d listings", missingErr, world.calls(clientmocks.MethodSites))
		}
	})

	t.Run("a site that was created anew is retried transparently", func(t *testing.T) {
		t.Parallel()

		world := newWorld(t, terminal{})

		_, _ = world.application.Session(t.Context(), app.Selection{})

		// The site keeps its name and gets another identifier.
		world.client.SitesResult = []api.Site{{ID: "site-9", Name: "Default", InternalReference: "default"}}
		world.client.ClientsFunc = func(_ context.Context, site api.Site) ([]api.Client, humane.Error) {
			if site.ID != "site-9" {
				return nil, humane.Wrap(&transport.StatusError{StatusCode: http.StatusNotFound}, "The controller does not know the site.", "List the sites.")
			}

			return []api.Client{{Name: "nas"}}, nil
		}

		session, sessionErr := world.application.Session(t.Context(), app.Selection{})
		if sessionErr != nil {
			t.Fatalf("Session: %v", sessionErr)
		}

		clients, clientsErr := session.Client.Clients(t.Context(), session.Site)
		if clientsErr != nil || len(clients) != 1 {
			t.Fatalf("Clients = %v, %v; want the call to be repeated with the fresh site", clients, clientsErr)
		}

		// The cache was repaired on the way: the next session starts fresh.
		next, _ := world.application.Session(t.Context(), app.Selection{})
		if next.Site.ID != "site-9" {
			t.Errorf("the next session uses the site %q, want the fresh one", next.Site.ID)
		}
	})

	t.Run("after the time to live the controller is asked again", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
		world := newWorld(t, terminal{})
		world.cache.Clock = func() time.Time { return now }

		_, _ = world.application.Session(t.Context(), app.Selection{})
		now = now.Add(app.SitesTTL)
		_, _ = world.application.Session(t.Context(), app.Selection{})

		if got := world.calls(clientmocks.MethodSites); got != 2 {
			t.Errorf("the sites were listed %d times, want twice", got)
		}
	})

	t.Run("without the cache every session lists the sites", func(t *testing.T) {
		t.Parallel()

		world := newWorld(t, terminal{})
		world.application.DisableCache()

		_, _ = world.application.Session(t.Context(), app.Selection{})
		_, _ = world.application.Session(t.Context(), app.Selection{})

		if got := world.calls(clientmocks.MethodSites); got != 2 || world.cache.Len() != 0 {
			t.Errorf("%d listings and %d cache entries, want 2 and 0", got, world.cache.Len())
		}
	})

	t.Run("saving the configuration drops what was cached about controllers", func(t *testing.T) {
		t.Parallel()

		world := newWorld(t, terminal{answered: true})

		_, _ = world.application.Session(t.Context(), app.Selection{})
		_, _ = world.application.Theme(t.Context(), app.ThemeSelection{Terminal: true})

		file, _ := world.application.Config(t.Context())
		file.CurrentContext = "lake"

		if saveErr := world.application.SaveConfig(t.Context(), file); saveErr != nil {
			t.Fatalf("SaveConfig: %v", saveErr)
		}

		_, _ = world.application.Session(t.Context(), app.Selection{})

		if got := world.calls(clientmocks.MethodSites); got != 2 {
			t.Errorf("the sites were listed %d times, want again after the change", got)
		}

		// The terminal's background has nothing to do with the configuration.
		var remembered map[string]bool
		if !terminalRemembered(t, world.cache, &remembered) {
			t.Errorf("saving the configuration forgot the terminal's background")
		}
	})
}

// terminalRemembered reports whether the cache holds a terminal background.
func terminalRemembered(t *testing.T, store *cachemocks.Store, target any) bool {
	t.Helper()

	for _, call := range store.Calls() {
		if call.Method == cachemocks.MethodSet && call.Namespace == app.CacheTerminal {
			return store.Get(t.Context(), app.CacheTerminal, call.Key, target)
		}
	}

	return false
}

func TestSecretIsReadOncePerProcess(t *testing.T) {
	t.Parallel()

	world := newWorld(t, terminal{})
	account := config.Account{Name: "local", Type: config.AccountLocal}

	gets := func() int {
		count := 0

		for _, call := range world.credentials.Calls() {
			if call.Method == "Get" {
				count++
			}
		}

		return count
	}

	for range 3 {
		if _, sessionErr := world.application.Session(t.Context(), app.Selection{}); sessionErr != nil {
			t.Fatalf("Session: %v", sessionErr)
		}

		if secret, secretErr := world.application.Secret(t.Context(), account); secretErr != nil || secret.APIKey != "key" {
			t.Fatalf("Secret = %v, %v", secret, secretErr)
		}
	}

	if gets() != 1 {
		t.Errorf("the credential store was read %d times, want once", gets())
	}

	// A new key is seen after the memo is dropped, and a failed read is not
	// remembered.
	world.credentials.Seed("local", credential.Secret{APIKey: "rotated"})
	world.application.ForgetSecrets()

	if secret, _ := world.application.Secret(t.Context(), account); secret.APIKey != "rotated" || gets() != 2 {
		t.Errorf("after forgetting: key %q after %d reads", secret.APIKey, gets())
	}

	for range 2 {
		if _, missingErr := world.application.Secret(t.Context(), config.Account{Name: "nobody"}); missingErr == nil {
			t.Fatalf("a missing secret was found")
		}
	}

	if gets() != 4 {
		t.Errorf("failed reads were memoized: %d reads, want 4", gets())
	}
}

func TestControllerInfoIsCached(t *testing.T) {
	t.Parallel()

	world := newWorld(t, terminal{})
	world.client.InfoFunc = func(context.Context) (api.Info, humane.Error) {
		return api.Info{ApplicationVersion: "9.4.19"}, nil
	}

	session, sessionErr := world.application.Session(t.Context(), app.Selection{})
	if sessionErr != nil {
		t.Fatalf("Session: %v", sessionErr)
	}

	for range 3 {
		info, infoErr := world.application.ControllerInfo(t.Context(), session)
		if infoErr != nil || info.ApplicationVersion != "9.4.19" {
			t.Fatalf("ControllerInfo = %+v, %v", info, infoErr)
		}
	}

	if got := world.calls(clientmocks.MethodInfo); got != 1 {
		t.Errorf("the controller was asked %d times, want once", got)
	}
}

func TestDefaultCache(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		cacheDir    bool
		environment map[string]string
		wantOnDisk  bool
	}{
		{name: "a cache directory gives a cache on disk", cacheDir: true, wantOnDisk: true},
		{name: "no cache directory, no cache"},
		{name: "UNIFI_NO_CACHE=1 turns it off", cacheDir: true, environment: map[string]string{"UNIFI_NO_CACHE": "1"}},
		{name: "UNIFI_NO_CACHE=true turns it off", cacheDir: true, environment: map[string]string{"UNIFI_NO_CACHE": "true"}},
		{name: "UNIFI_NO_CACHE=0 leaves it on", cacheDir: true, environment: map[string]string{"UNIFI_NO_CACHE": "0"}, wantOnDisk: true},
		{name: "an empty UNIFI_NO_CACHE leaves it on", cacheDir: true, environment: map[string]string{"UNIFI_NO_CACHE": ""}, wantOnDisk: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			directory := t.TempDir()
			paths := config.Paths{LogFile: filepath.Join(directory, "unifi.log")}

			if tc.cacheDir {
				paths.CacheDir = filepath.Join(directory, "cache")
			}

			application := app.New(
				app.WithPaths(paths),
				app.WithEnvironment(func(key string) (string, bool) {
					value, set := tc.environment[key]

					return value, set
				}),
				app.WithConfigStore(configmocks.NewStore(config.Default())),
				app.WithCredentials(credentialmocks.NewStore("memory")),
			)
			defer application.Close(context.Background())

			store := application.Cache()
			_ = store.Set(t.Context(), app.CacheSites, "key", []string{"x"}, time.Minute)

			var got []string
			if hit := store.Get(t.Context(), app.CacheSites, "key", &got); hit != tc.wantOnDisk || (store.Location() != "") != tc.wantOnDisk {
				t.Errorf("hit %t at %q, want a cache on disk: %t", hit, store.Location(), tc.wantOnDisk)
			}

			// The application's cache refuses what looks like a secret of a
			// controller object, not only the generic names.
			if tc.wantOnDisk {
				setErr := store.Set(t.Context(), app.CacheSnapshot, "wifi", map[string]any{"security": map[string]any{"x_passphrase": "p"}}, time.Minute)
				if !cache.IsSecret(setErr) {
					t.Errorf("a passphrase was cached: %v", setErr)
				}
			}

			application.DisableCache()

			if application.Cache().Get(t.Context(), app.CacheSites, "key", &got) {
				t.Errorf("a disabled cache had a hit")
			}
		})
	}
}

func TestLogFileIsOpenedByTheFirstRecord(t *testing.T) {
	t.Parallel()

	logFile := filepath.Join(t.TempDir(), "state", "unifi-cli", "unifi.log")

	application := app.New(
		app.WithPaths(config.Paths{LogFile: logFile}),
		app.WithEnvironment(func(string) (string, bool) { return "", false }),
		app.WithConfigStore(configmocks.NewStore(config.Default())),
		app.WithCredentials(credentialmocks.NewStore("memory")),
	)

	// Deriving loggers and asking for the level opens nothing.
	logger := application.Logger().With("component", "test").WithGroup("request")
	logger.Debug("below the level")

	if _, statErr := os.Stat(filepath.Dir(logFile)); statErr == nil {
		t.Fatalf("the log directory was created before anything was logged")
	}

	logger.Warn("first record", "attempt", 1)
	application.Logger().Info("second record")
	application.Close(context.Background())

	written, readErr := os.ReadFile(logFile)
	if readErr != nil {
		t.Fatalf("read the log: %v", readErr)
	}

	for _, want := range []string{`"msg":"first record"`, `"component":"test"`, `"request":{"attempt":1}`, `"msg":"second record"`, `"version":"dev"`} {
		if !strings.Contains(string(written), want) {
			t.Errorf("the log lacks %s:\n%s", want, written)
		}
	}

	if strings.Contains(string(written), "below the level") {
		t.Errorf("a record below the level was written:\n%s", written)
	}

	// An injected logger is used as it is.
	injected := app.New(app.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))),
		app.WithPaths(config.Paths{LogFile: logFile + ".unused"}),
		app.WithConfigStore(configmocks.NewStore(config.Default())),
		app.WithCredentials(credentialmocks.NewStore("memory")))
	injected.Logger().Error("goes nowhere")
	injected.Close(context.Background())

	if _, statErr := os.Stat(logFile + ".unused"); statErr == nil {
		t.Errorf("an application with an injected logger opened a log file")
	}
}

// contextKey marks the caller's context in the tracing test.
type contextKey struct{}

// Tracing is set up once, by whoever loads the configuration first, with
// that caller's context, however many clients are built at the same time.
func TestTracingStartsOnceWithTheCallersContext(t *testing.T) {
	t.Parallel()

	file := config.Default()
	file.Preferences.Telemetry.OTLPEndpoint = "http://127.0.0.1:4318"

	var (
		mu       sync.Mutex
		built    int
		marked   []bool
		canceled []bool
	)

	application := app.New(
		app.WithPaths(config.Paths{LogFile: filepath.Join(t.TempDir(), "unifi.log")}),
		app.WithEnvironment(func(string) (string, bool) { return "", false }),
		app.WithConfigStore(configmocks.NewStore(file)),
		app.WithCredentials(credentialmocks.NewStore("memory")),
		app.WithTraceExporter(func(ctx context.Context, endpoint string) (sdktrace.SpanExporter, error) {
			mu.Lock()
			defer mu.Unlock()

			built++
			marked = append(marked, ctx.Value(contextKey{}) == endpoint)
			canceled = append(canceled, ctx.Err() != nil)

			return tracetest.NewInMemoryExporter(), nil
		}),
	)
	defer application.Close(context.Background())

	ctx, cancel := context.WithCancel(context.WithValue(t.Context(), contextKey{}, "http://127.0.0.1:4318"))

	var group sync.WaitGroup

	for range 32 {
		group.Go(func() {
			if _, loadErr := application.Config(ctx); loadErr != nil {
				t.Errorf("Config: %v", loadErr)
			}

			_ = application.Client(app.Connection{BaseURL: "http://127.0.0.1:1"})
			_ = application.SiteManager("key", app.Cloud{})
		})
	}

	group.Wait()

	// The command ends; the exporter must have outlived its context.
	cancel()

	mu.Lock()
	defer mu.Unlock()

	if built != 1 {
		t.Fatalf("%d trace exporters were built, want exactly one", built)
	}

	if !marked[0] || canceled[0] {
		t.Errorf("the exporter got the caller's context: %t, already canceled: %t; want the caller's values and no cancellation", marked[0], canceled[0])
	}
}

func TestTracingStaysOffWithoutAnEndpoint(t *testing.T) {
	t.Parallel()

	built := 0

	application := app.New(
		app.WithPaths(config.Paths{LogFile: filepath.Join(t.TempDir(), "unifi.log")}),
		app.WithEnvironment(func(string) (string, bool) { return "", false }),
		app.WithConfigStore(configmocks.NewStore(config.Default())),
		app.WithCredentials(credentialmocks.NewStore("memory")),
		app.WithTraceExporter(func(context.Context, string) (sdktrace.SpanExporter, error) {
			built++

			return tracetest.NewInMemoryExporter(), nil
		}),
	)
	defer application.Close(context.Background())

	_, _ = application.Config(t.Context())
	_ = application.Client(app.Connection{BaseURL: "http://127.0.0.1:1"})

	if built != 0 {
		t.Errorf("an exporter was built without an endpoint")
	}
}

func TestGlyphPreferenceDecidesTheBorderToo(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		glyphs     string
		wantASCII  bool
		wantCorner string
	}{
		{name: "ascii glyphs come with an ASCII border", glyphs: "ascii", wantASCII: true, wantCorner: "+"},
		{name: "unicode glyphs keep the theme's border", glyphs: "unicode", wantCorner: "╭"},
		{name: "no preference keeps the theme's glyphs and border", wantCorner: "╭"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			world := newWorld(t, terminal{})
			world.config.File.Preferences.Glyphs = tc.glyphs

			resolved, themeErr := world.application.Theme(t.Context(), app.ThemeSelection{})
			if themeErr != nil {
				t.Fatalf("Theme: %v", themeErr)
			}

			if isASCII := resolved.Glyphs.Set == theme.GlyphsASCII; isASCII != tc.wantASCII || resolved.Border.TopLeft != tc.wantCorner {
				t.Errorf("glyph set %q with the corner %q, want ASCII %t and %q", resolved.Glyphs.Set, resolved.Border.TopLeft, tc.wantASCII, tc.wantCorner)
			}
		})
	}
}
