package app

import (
	"context"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/cache"
	"github.com/spechtlabs/unifi-cli/pkg/cache/disk"
	"github.com/spechtlabs/unifi-cli/pkg/cache/nocache"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
)

// The namespaces of the cache. Everything but the terminal's background
// describes a controller and is dropped whenever the configuration changes.
const (
	// CacheSites holds the site list of a controller.
	CacheSites = "sites"

	// CacheInfo holds the version of a controller.
	CacheInfo = "info"

	// CacheCompletion holds the candidates of shell completions.
	CacheCompletion = "completion"

	// CacheSnapshot holds the last data a live view showed, so that it can
	// paint at once the next time.
	CacheSnapshot = "snapshot"

	// CacheTerminal holds whether a terminal's background is dark.
	CacheTerminal = "terminal"
)

// How long cached values are served.
const (
	// SitesTTL is how long a controller's site list is trusted. Sites
	// change rarely, and a stale list repairs itself: see Session.
	SitesTTL = 10 * time.Minute

	// InfoTTL is how long a controller's version is trusted.
	InfoTTL = 10 * time.Minute

	// CompletionTTL is how long completion candidates are served: long
	// enough to make repeated Tab presses instant, short enough to notice a
	// new client soon.
	CompletionTTL = time.Minute

	// SnapshotTTL is how long the last data of a live view is worth
	// painting before the fresh data arrives.
	SnapshotTTL = 24 * time.Hour

	// TerminalTTL is how long a terminal's background is remembered.
	TerminalTTL = 24 * time.Hour
)

// controllerNamespaces are the namespaces that describe controllers.
func controllerNamespaces() []string {
	return []string{CacheSites, CacheInfo, CacheCompletion, CacheSnapshot}
}

// defaultCache builds the cache of an installation: files in the state
// directory, or nothing at all when there is no cache directory or
// UNIFI_NO_CACHE turns the cache off.
func defaultCache(resolved options) cache.Store {
	if resolved.paths.CacheDir == "" || truthy(resolved.lookupEnv, config.EnvNoCache) {
		return nocache.New()
	}

	return disk.New(resolved.paths.CacheDir,
		disk.WithClock(resolved.clock),
		disk.WithSecretMatcher(func(key, parent string) bool {
			return cache.LooksSecret(key, parent) || manifest.IsSecretKey(key, parent)
		}),
	)
}

// truthy reports whether an environment variable switches something on.
func truthy(lookupEnv func(string) (string, bool), variable string) bool {
	value, set := lookupEnv(variable)
	if !set {
		return false
	}

	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "0", "false", "no", "off":
		return false
	}

	return true
}

// Cache returns the on-disk cache, or a store that remembers nothing after
// DisableCache. It never holds secrets: see pkg/cache.
func (app *App) Cache() cache.Store {
	app.mu.Lock()
	defer app.mu.Unlock()

	if app.cacheDisabled {
		return nocache.New()
	}

	return app.options.cache
}

// DisableCache turns the cache off for the rest of the process. The root
// command calls it for --no-cache.
func (app *App) DisableCache() {
	app.mu.Lock()
	defer app.mu.Unlock()

	app.cacheDisabled = true
}

// InvalidateCache drops everything that was cached about controllers. It is
// called when the configuration changes (a sign-in, a sign-out, another
// context or site) and when a controller answers in a way that suggests the
// cache is stale. Failing to clear is logged, not reported: the entries
// expire on their own.
func (app *App) InvalidateCache(ctx context.Context) {
	if clearErr := app.Cache().Clear(ctx, controllerNamespaces()...); clearErr != nil {
		app.options.logger.Warn("the cache could not be cleared", "error", clearErr.Error())
	}
}

// ControllerKey identifies what a context talks to, as the key of cached
// values: the account, and the address or console of the controller. Two
// contexts for different sites of one controller share it.
func ControllerKey(resolved config.Resolved) string {
	return strings.Join([]string{
		resolved.Account.Name, string(resolved.Account.Type),
		resolved.Controller.Address, resolved.Controller.ConsoleID, resolved.Controller.CloudAddress,
	}, "\n")
}

// store caches a value and logs a failure to do so.
func (app *App) store(ctx context.Context, namespace, key string, value any, timeToLive time.Duration) {
	if setErr := app.Cache().Set(ctx, namespace, key, value, timeToLive); setErr != nil {
		app.options.logger.Debug("a value was not cached", "namespace", namespace, "error", setErr.Error())
	}
}

// fetchSites asks the controller for its sites and caches the answer.
func (app *App) fetchSites(ctx context.Context, resolved config.Resolved, client unifi.Client) ([]api.Site, humane.Error) {
	sites, sitesErr := client.Sites(ctx)
	if sitesErr != nil {
		return nil, sitesErr
	}

	app.store(ctx, CacheSites, ControllerKey(resolved), sites, SitesTTL)

	return sites, nil
}

// ControllerInfo returns the controller's version, from the cache when it
// was asked for in the last minutes. Use it where the version decorates the
// output; a health check such as `unifi ctx describe` asks the controller
// itself.
func (app *App) ControllerInfo(ctx context.Context, session Session) (api.Info, humane.Error) {
	key := ControllerKey(session.Resolved)

	var info api.Info
	if app.Cache().Get(ctx, CacheInfo, key, &info) && info.ApplicationVersion != "" {
		return info, nil
	}

	info, infoErr := session.Client.Info(ctx)
	if infoErr != nil {
		return api.Info{}, infoErr
	}

	app.store(ctx, CacheInfo, key, info, InfoTTL)

	return info, nil
}
