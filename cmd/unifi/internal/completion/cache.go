package completion

import (
	"context"
	"strings"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/config"
)

// fetchSession lists candidates that belong to a site.
type fetchSession func(ctx context.Context, session app.Session) ([]string, bool)

// fetchController lists candidates that belong to a controller or account.
type fetchController func(ctx context.Context, resolved config.Resolved) ([]string, bool)

// siteCandidates returns the candidates of one kind for the selected context
// and site. They come from the cache when they were listed in the last
// minute, which makes repeated Tab presses instant and needs neither the
// keychain nor the network; otherwise they are fetched within the completion
// timeout and remembered. Any failure yields no candidates: a completion
// never prints an error and never hangs the shell.
func siteCandidates(cmd *cobra.Command, application *app.App, kind string, fetch fetchSession) []string {
	selected := selection(cmd)

	return cached(cmd, application, selected, kind, func(ctx context.Context, _ config.Resolved) ([]string, bool) {
		session, sessionErr := application.Session(ctx, selected)
		if sessionErr != nil {
			return nil, false
		}

		return fetch(ctx, session)
	})
}

// controllerCandidates is siteCandidates for candidates that do not depend
// on the site, such as the sites themselves.
func controllerCandidates(cmd *cobra.Command, application *app.App, kind string, fetch fetchController) []string {
	selected := selection(cmd)
	selected.Site = ""

	return cached(cmd, application, selected, kind, fetch)
}

// cached serves candidates from the cache or fetches and stores them.
func cached(cmd *cobra.Command, application *app.App, selected app.Selection, kind string, fetch fetchController) []string {
	if noCache, _ := cmd.Flags().GetBool(support.FlagNoCache); noCache {
		application.DisableCache()
	}

	ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
	defer cancel()

	// Resolving reads the configuration file only.
	resolved, resolveErr := application.Resolve(ctx, selected)
	if resolveErr != nil {
		return nil
	}

	site := selected.Site
	if site == "" {
		site = resolved.Context.Site
	}

	key := strings.Join([]string{app.ControllerKey(resolved), strings.ToLower(site), kind}, "\n")

	var names []string
	if application.Cache().Get(ctx, app.CacheCompletion, key, &names) {
		return names
	}

	names, fetched := fetch(ctx, resolved)
	if !fetched {
		return nil
	}

	if setErr := application.Cache().Set(ctx, app.CacheCompletion, key, names, app.CompletionTTL); setErr != nil {
		application.Logger().Debug("completion candidates were not cached", "kind", kind, "error", setErr.Error())
	}

	return names
}

// connect builds a client for an already resolved context.
func connect(ctx context.Context, application *app.App, resolved config.Resolved) (unifi.Client, bool) {
	client, connectErr := application.ConnectResolved(ctx, resolved)

	return client, connectErr == nil
}
