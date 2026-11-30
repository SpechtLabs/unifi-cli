package dashboard

import (
	"time"

	tea "charm.land/bubbletea/v2"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/dashboard"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// DefaultRefresh is the interval between refreshes unless WithRefresh says
// otherwise.
const DefaultRefresh = 5 * time.Second

// MinRefresh is the shortest refresh interval the dashboard accepts, to
// spare the controller.
const MinRefresh = time.Second

// ThemeChoice is one theme the dashboard can switch to, resolved for both
// schemes.
type ThemeChoice struct {
	// Name is the theme's name.
	Name string

	// Dark is the theme resolved for dark terminals.
	Dark theme.Theme

	// Light is the theme resolved for light terminals.
	Light theme.Theme
}

// LoadFunc starts loading a snapshot of a site and returns the command
// whose message is a LoadedMsg. It must not block.
type LoadFunc func(site api.Site) tea.Cmd

// LookupFunc starts reading the cached snapshot of a site and returns the
// command whose message is a CachedMsg. It must not block.
type LookupFunc func(site api.Site) tea.Cmd

// modelOptions holds the model's collaborators and settings.
type modelOptions struct {
	layout      config.Dashboard
	refresh     time.Duration
	load        LoadFunc
	sites       []api.Site
	site        api.Site
	contextName string
	themes      []ThemeChoice
	themeIndex  int
	scheme      theme.Scheme
	cached      *dashboard.Snapshot
	connect     func() tea.Cmd
	lookup      LookupFunc
	clock       func() time.Time
	detect      bool
}

// ModelOption configures a Model.
type ModelOption func(*modelOptions)

// WithLayout sets the widgets of the Overview tab.
func WithLayout(layoutConfig config.Dashboard) ModelOption {
	return func(options *modelOptions) { options.layout = layoutConfig }
}

// WithRefresh sets the interval between refreshes.
func WithRefresh(interval time.Duration) ModelOption {
	return func(options *modelOptions) { options.refresh = interval }
}

// WithLoader injects how snapshots are loaded.
func WithLoader(load LoadFunc) ModelOption {
	return func(options *modelOptions) { options.load = load }
}

// WithSites supplies the controller's sites, for the site switcher.
func WithSites(sites []api.Site) ModelOption {
	return func(options *modelOptions) { options.sites = sites }
}

// WithSite sets the site shown first.
func WithSite(site api.Site) ModelOption {
	return func(options *modelOptions) { options.site = site }
}

// WithContextName sets the context name shown before the first snapshot
// arrives.
func WithContextName(name string) ModelOption {
	return func(options *modelOptions) { options.contextName = name }
}

// WithThemes supplies the themes `t` cycles through.
func WithThemes(themes []ThemeChoice) ModelOption {
	return func(options *modelOptions) { options.themes = themes }
}

// WithThemeIndex selects the theme shown first among those of WithThemes.
func WithThemeIndex(index int) ModelOption {
	return func(options *modelOptions) { options.themeIndex = index }
}

// WithScheme selects the color scheme shown first.
func WithScheme(scheme theme.Scheme) ModelOption {
	return func(options *modelOptions) { options.scheme = scheme }
}

// WithCached supplies the snapshot of an earlier run. The model paints it
// at once, marked as cached in the header, and replaces it part by part as
// fresh data arrives.
func WithCached(snapshot dashboard.Snapshot) ModelOption {
	return func(options *modelOptions) { options.cached = &snapshot }
}

// WithConnector makes the model connect by itself: the command resolves
// the session and answers with a ConnectedMsg, which brings the site, the
// loader and the cache lookup. The first frame is then drawn before any
// network or keychain access. The site and the context name given through
// the other options are shown while the connection is made.
func WithConnector(connect func() tea.Cmd) ModelOption {
	return func(options *modelOptions) { options.connect = connect }
}

// WithCacheLookup injects how the cached snapshot of a site is read, at
// start and whenever the site is switched.
func WithCacheLookup(lookup LookupFunc) ModelOption {
	return func(options *modelOptions) { options.lookup = lookup }
}

// WithClock injects the clock the model reads the age of cached data and
// the end of a throttling pause from.
func WithClock(clock func() time.Time) ModelOption {
	return func(options *modelOptions) { options.clock = clock }
}

// WithSchemeDetection makes the model ask the terminal for its background
// color when it starts and follow the answer, instead of the caller
// querying the terminal before the first frame.
func WithSchemeDetection(detect bool) ModelOption {
	return func(options *modelOptions) { options.detect = detect }
}

// resolveModelOptions applies the options over the production defaults.
func resolveModelOptions(optionFunctions []ModelOption) modelOptions {
	resolved := modelOptions{scheme: theme.Dark}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	if len(resolved.layout.Rows) == 0 {
		resolved.layout = config.DefaultDashboard()
	}

	if resolved.refresh <= 0 {
		resolved.refresh = DefaultRefresh
	}

	resolved.refresh = max(resolved.refresh, MinRefresh)

	if len(resolved.themes) == 0 {
		resolved.themes = []ThemeChoice{{Name: theme.DefaultName, Dark: theme.Default(theme.Dark), Light: theme.Default(theme.Light)}}
	}

	if resolved.themeIndex < 0 || resolved.themeIndex >= len(resolved.themes) {
		resolved.themeIndex = 0
	}

	if resolved.clock == nil {
		resolved.clock = time.Now
	}

	if resolved.scheme != theme.Light {
		resolved.scheme = theme.Dark
	}

	return resolved
}
