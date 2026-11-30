package dashboard

import (
	"time"

	tea "charm.land/bubbletea/v2"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/config"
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
	historySize int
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

// WithHistorySize sets how many live samples the model keeps for the live
// graphs.
func WithHistorySize(size int) ModelOption {
	return func(options *modelOptions) { options.historySize = size }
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

	if resolved.scheme != theme.Light {
		resolved.scheme = theme.Dark
	}

	return resolved
}
