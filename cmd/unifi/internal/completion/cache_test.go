package completion_test

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	cachemocks "github.com/spechtlabs/unifi-cli/pkg/cache/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	clientmocks "github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	configmocks "github.com/spechtlabs/unifi-cli/pkg/config/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	credentialmocks "github.com/spechtlabs/unifi-cli/pkg/credential/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// shell is an installation whose completions are pressed again and again:
// every Tab press is a new process, so a new application, on the same cache.
type shell struct {
	client      *clientmocks.Client
	credentials *credentialmocks.Store
	cache       *cachemocks.Store
	config      *configmocks.Store
	now         time.Time
}

func newShell() *shell {
	file := config.Default()
	file.CurrentContext = "home"
	file.SetAccount(config.Account{Name: "local", Type: config.AccountLocal})
	file.SetController(config.Controller{Name: "udm", Address: "https://unifi.test"})
	file.SetContext(config.Context{Name: "home", Account: "local", Controller: "udm", Site: "Default"})
	file.SetContext(config.Context{Name: "lake", Account: "local", Controller: "udm", Site: "Lake House"})

	created := &shell{
		client:      clientmocks.NewClient(),
		credentials: credentialmocks.NewStore("memory"),
		cache:       cachemocks.NewStore(),
		config:      configmocks.NewStore(file),
		now:         time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC),
	}

	created.cache.Clock = func() time.Time { return created.now }
	created.credentials.Seed("local", credential.Secret{APIKey: "key"})
	created.client.SitesResult = []api.Site{{ID: "site-1", Name: "Default", InternalReference: "default"}, {ID: "site-2", Name: "Lake House", InternalReference: "lake"}}
	created.client.ClientsFunc = func(_ context.Context, site api.Site) ([]api.Client, humane.Error) {
		if site.ID == "site-2" {
			return []api.Client{{Name: "boat", IP: "10.2.0.5"}}, nil
		}

		return []api.Client{{Name: "nas", IP: "10.0.0.5"}, {Name: "printer", IP: "10.0.0.9"}}, nil
	}
	created.client.DevicesResult = []api.Device{
		{Name: "Core Switch", Model: "USW Pro 24", MAC: "aa:bb:cc:00:00:01", Ports: []api.Port{{Idx: 1, Name: "Uplink", Enabled: true, Up: true, SpeedMbps: 10000}, {Idx: 26, Name: "NAS", Enabled: true}}},
		{Name: "AP Hall", Model: "U7 Pro"},
	}

	return created
}

// press runs one completion in a fresh application, like a Tab press does.
func (shell *shell) press(t *testing.T, complete func(*app.App) completion.Func, args []string, flags ...string) []string {
	t.Helper()

	application := app.New(
		app.WithPaths(config.Paths{LogFile: t.TempDir() + "/unifi.log"}),
		app.WithEnvironment(func(string) (string, bool) { return "", false }),
		app.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))),
		app.WithConfigStore(shell.config),
		app.WithCredentials(shell.credentials),
		app.WithCache(shell.cache),
		app.WithThemes(fstest.MapFS{}),
		app.WithClientFactory(func(app.Connection) unifi.Client { return shell.client }),
		app.WithDarkBackground(func() bool {
			t.Errorf("a completion resolved the color scheme")

			return true
		}),
	)
	defer application.Close(context.Background())

	cmd := &cobra.Command{Use: "unifi"}
	support.AddGlobalFlags(cmd)
	cmd.SetContext(t.Context())

	if parseErr := cmd.ParseFlags(flags); parseErr != nil {
		t.Fatalf("parse %v: %v", flags, parseErr)
	}

	names, directive := complete(application)(cmd, args, "")
	if directive&cobra.ShellCompDirectiveError != 0 || directive&cobra.ShellCompDirectiveNoFileComp == 0 {
		t.Errorf("directive = %d, want no error and no file completion", directive)
	}

	return names
}

// reads counts the reads of the credential store.
func (shell *shell) reads() int {
	count := 0

	for _, call := range shell.credentials.Calls() {
		if call.Method == "Get" {
			count++
		}
	}

	return count
}

func TestCandidatesAreCached(t *testing.T) {
	t.Parallel()

	descriptor := resource.Descriptor{Kind: "Network"}

	cases := []struct {
		name     string
		complete func(*app.App) completion.Func
		args     []string
		want     []string
	}{
		{name: "clients", complete: completion.Clients, want: []string{"nas\t10.0.0.5", "printer\t10.0.0.9"}},
		{name: "devices", complete: completion.Devices, want: []string{"Core Switch\tUSW Pro 24", "AP Hall\tU7 Pro"}},
		{name: "ports of a device", complete: completion.DevicePorts, args: []string{"Core Switch"}, want: []string{"Uplink\tport 1 · up · 10 GbE", "NAS\tport 26 · down"}},
		{name: "sites", complete: completion.Sites, want: []string{"Default", "Lake House"}},
		{name: "admins", complete: completion.Admins, want: nil},
		{name: "resources", complete: func(application *app.App) completion.Func { return completion.Resources(application, descriptor) }, want: nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			shell := newShell()

			first := shell.press(t, tc.complete, tc.args)
			if tc.want != nil && !slices.Equal(first, tc.want) {
				t.Fatalf("first press = %q, want %q", first, tc.want)
			}

			requests, reads := len(shell.client.Calls()), shell.reads()
			if requests == 0 || reads != 1 {
				t.Fatalf("the first press made %d requests and %d keychain reads, want some and one", requests, reads)
			}

			// The second and third press are answered from the cache: no
			// request, and the keychain is not even opened.
			for range 2 {
				if again := shell.press(t, tc.complete, tc.args); !slices.Equal(again, first) {
					t.Errorf("a cached press = %q, want %q", again, first)
				}
			}

			if len(shell.client.Calls()) != requests || shell.reads() != reads {
				t.Errorf("cached presses made %d requests and %d keychain reads", len(shell.client.Calls())-requests, shell.reads()-reads)
			}

			// After a minute the candidates are fetched again.
			shell.now = shell.now.Add(app.CompletionTTL)
			shell.press(t, tc.complete, tc.args)

			if len(shell.client.Calls()) == requests {
				t.Errorf("expired candidates were served")
			}
		})
	}
}

func TestCandidatesAreKeptApart(t *testing.T) {
	t.Parallel()

	shell := newShell()

	home := shell.press(t, completion.Clients, nil)
	lake := shell.press(t, completion.Clients, nil, "--context", "lake")
	site := shell.press(t, completion.Clients, nil, "--site", "Lake House")

	if !slices.Equal(home, []string{"nas\t10.0.0.5", "printer\t10.0.0.9"}) || !slices.Equal(lake, []string{"boat\t10.2.0.5"}) || !slices.Equal(site, lake) {
		t.Errorf("home %q, lake %q, --site %q", home, lake, site)
	}

	// The --site flag and the context for that site name the same thing and
	// share an entry, in whatever case the site was typed.
	requests := len(shell.client.Calls())
	shell.press(t, completion.Clients, nil, "--site", "lake house")

	if len(shell.client.Calls()) != requests {
		t.Errorf("the same site under another spelling was fetched again")
	}

	// The ports of two devices are two entries.
	if ports := shell.press(t, completion.DevicePorts, []string{"AP Hall"}); len(ports) != 0 {
		t.Errorf("ports of the access point = %q", ports)
	}

	if ports := shell.press(t, completion.DevicePorts, []string{"core switch"}); !slices.Equal(ports, []string{"Uplink\tport 1 · up · 10 GbE", "NAS\tport 26 · down"}) {
		t.Errorf("ports of the switch = %q", ports)
	}
}

func TestCandidatesFailQuietly(t *testing.T) {
	t.Parallel()

	t.Run("a failure is not cached and completes nothing", func(t *testing.T) {
		t.Parallel()

		shell := newShell()
		working := shell.client.ClientsFunc
		shell.client.ClientsFunc = func(context.Context, api.Site) ([]api.Client, humane.Error) {
			return nil, humane.New("The controller is down.", "Wait.")
		}

		if names := shell.press(t, completion.Clients, nil); len(names) != 0 {
			t.Fatalf("a failed fetch completed %q", names)
		}

		shell.client.ClientsFunc = working

		if names := shell.press(t, completion.Clients, nil); len(names) != 2 {
			t.Errorf("after the controller came back: %q, want the clients", names)
		}
	})

	t.Run("an unknown context completes nothing", func(t *testing.T) {
		t.Parallel()

		shell := newShell()

		if names := shell.press(t, completion.Clients, nil, "--context", "attic"); len(names) != 0 || len(shell.client.Calls()) != 0 {
			t.Errorf("completed %q after %d requests", names, len(shell.client.Calls()))
		}
	})

	t.Run("a cache that cannot store still completes", func(t *testing.T) {
		t.Parallel()

		shell := newShell()
		shell.cache.SetError = humane.New("The disk is full.", "Free some space.")

		if names := shell.press(t, completion.Clients, nil); len(names) != 2 {
			t.Errorf("completed %q, want the clients", names)
		}
	})

	t.Run("--no-cache fetches every time and stores nothing", func(t *testing.T) {
		t.Parallel()

		shell := newShell()

		shell.press(t, completion.Clients, nil, "--no-cache")
		requests := len(shell.client.Calls())
		shell.press(t, completion.Clients, nil, "--no-cache")

		if len(shell.client.Calls()) != 2*requests || shell.cache.Len() != 0 {
			t.Errorf("%d requests after two presses of %d each, %d cache entries", len(shell.client.Calls()), requests, shell.cache.Len())
		}
	})
}

func TestContextsAreDescribedByWhatTheyPointAt(t *testing.T) {
	t.Parallel()

	shell := newShell()
	shell.config.File.SetContext(config.Context{Name: "bare", Account: "local", Controller: "udm"})

	names := shell.press(t, completion.Contexts, nil)

	want := []string{"home\tudm · Default", "lake\tudm · Lake House", "bare\tudm"}
	if !slices.Equal(names, want) {
		t.Errorf("contexts complete as %q, want %q", names, want)
	}

	if schemes, _ := completion.Fixed(support.ColorSchemes()...)(nil, nil, ""); !slices.Equal(schemes, []string{"auto", "dark", "light"}) {
		t.Errorf("color schemes = %q", schemes)
	}
}

func TestKnownClientsAreDescribedByAliasElseHostname(t *testing.T) {
	t.Parallel()

	shell := newShell()
	shell.client.ListResourceSummariesFunc = func(context.Context, api.Site, resource.Descriptor) ([]api.Manifest, humane.Error) {
		return []api.Manifest{
			{Metadata: api.Metadata{Name: "aa:bb:cc:00:00:10"}, Spec: map[string]any{"name": "Printer", "fixed_ip": "10.0.0.9"}, Status: map[string]any{"hostname": "BRN3C2AF4"}},
			{Metadata: api.Metadata{Name: "aa:bb:cc:00:00:11"}, Spec: map[string]any{"fixed_ip": "10.0.0.11"}, Status: map[string]any{"hostname": "thermostat"}},
			{Metadata: api.Metadata{Name: "aa:bb:cc:00:00:12"}, Spec: map[string]any{"fixed_ip": "10.0.0.12"}},
			{Metadata: api.Metadata{Name: "aa:bb:cc:00:00:13"}, Spec: map[string]any{}},
		}, nil
	}

	got := shell.press(t, func(application *app.App) completion.Func {
		descriptor, _ := application.Registry().Lookup("known-clients")

		return completion.Resources(application, descriptor)
	}, nil)

	want := []string{
		"aa:bb:cc:00:00:10\tPrinter",
		"aa:bb:cc:00:00:11\tthermostat",
		"aa:bb:cc:00:00:12\t10.0.0.12",
		"aa:bb:cc:00:00:13",
	}
	if !slices.Equal(got, want) {
		t.Errorf("candidates = %q, want %q", got, want)
	}
}
