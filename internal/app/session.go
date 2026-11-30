package app

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi"
	"github.com/spechtlabs/unifi-cli/pkg/client/unifi/unifisites"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
)

// networkPrefix is the path of the UniFi Network application on a UniFi OS
// console.
const networkPrefix = "/proxy/network"

// defaultSiteName is the name of the site every controller starts with.
const defaultSiteName = "Default"

// Selection is what the --context and --site flags selected.
type Selection struct {
	// Context names the context; empty selects the current one.
	Context string

	// Site names the site; empty selects the context's default site.
	Site string
}

// Connection is everything needed to build a client for one controller.
type Connection struct {
	// BaseURL is the root of the UniFi Network application.
	BaseURL string

	// APIKey authenticates the calls.
	APIKey string

	// InsecureSkipTLSVerify disables certificate verification.
	InsecureSkipTLSVerify bool

	// CAFile is a PEM file with the controller's certificate authority.
	CAFile string
}

// Cloud tells how the cloud services of a UI account are reached. Its zero
// value is the production cloud.
type Cloud struct {
	// Address overrides the URL of the cloud services, for testing and the
	// demo cloud. Empty means the production services.
	Address string

	// InsecureSkipTLSVerify disables certificate verification. It only
	// takes effect together with Address: the production cloud is always
	// verified.
	InsecureSkipTLSVerify bool

	// CAFile is a PEM file with the certificate authority (or the
	// self-signed certificate) of the cloud at Address. Like
	// InsecureSkipTLSVerify it only takes effect together with Address: the
	// production cloud is verified with the system's authorities.
	CAFile string
}

// CloudOf returns how the cloud services behind a controller entry are
// reached.
func CloudOf(controller config.Controller) Cloud {
	return Cloud{Address: controller.CloudAddress, InsecureSkipTLSVerify: controller.InsecureSkipTLSVerify, CAFile: controller.CAFile}
}

// Session is a context that has been connected: a client for its controller
// and the site commands act on.
type Session struct {
	// Resolved is the context with its account and controller.
	Resolved config.Resolved

	// Client talks to the controller.
	Client unifi.Client

	// Sites lists the sites of the controller.
	Sites []api.Site

	// Site is the selected site.
	Site api.Site
}

// Resolve looks up the selected context without connecting.
func (app *App) Resolve(ctx context.Context, selection Selection) (config.Resolved, humane.Error) {
	file, loadErr := app.Config(ctx)
	if loadErr != nil {
		return config.Resolved{}, loadErr
	}

	return file.Resolve(selection.Context)
}

// Connect builds a client for the selected context's controller.
func (app *App) Connect(ctx context.Context, selection Selection) (config.Resolved, unifi.Client, humane.Error) {
	resolved, resolveErr := app.Resolve(ctx, selection)
	if resolveErr != nil {
		return config.Resolved{}, nil, resolveErr
	}

	client, connectErr := app.ConnectResolved(ctx, resolved)

	return resolved, client, connectErr
}

// ConnectResolved builds a client for an already resolved context.
func (app *App) ConnectResolved(ctx context.Context, resolved config.Resolved) (unifi.Client, humane.Error) {
	secret, secretErr := app.Secret(ctx, resolved.Account)
	if secretErr != nil {
		return nil, secretErr
	}

	baseURL, urlErr := app.networkURL(resolved, secret.APIKey)
	if urlErr != nil {
		return nil, urlErr
	}

	return app.options.newClient(Connection{
		BaseURL:               baseURL,
		APIKey:                secret.APIKey,
		InsecureSkipTLSVerify: resolved.Controller.InsecureSkipTLSVerify,
		CAFile:                resolved.Controller.CAFile,
	}), nil
}

// Secret returns the stored secret of an account. The credential store is
// asked once per account and process: on macOS every read of the keychain
// starts a helper program, which a command should pay for at most once.
func (app *App) Secret(ctx context.Context, account config.Account) (credential.Secret, humane.Error) {
	app.mu.Lock()
	memoized, known := app.secrets[account.Name]
	app.mu.Unlock()

	if known {
		return memoized, nil
	}

	secret, secretErr := app.options.credentials.Get(ctx, account.Name)
	if secretErr != nil {
		return credential.Secret{}, humane.Wrap(secretErr,
			fmt.Sprintf("No API key is stored for the account %q.", account.Name),
			"Sign in again with `unifi login`.",
			"Or provide a key for this run through the UNIFI_API_KEY environment variable.")
	}

	if secret.APIKey == "" {
		return credential.Secret{}, humane.New(
			fmt.Sprintf("The account %q has no API key.", account.Name),
			"Sign in again with `unifi login --api-key`.")
	}

	app.mu.Lock()
	defer app.mu.Unlock()

	if app.secrets == nil {
		app.secrets = map[string]credential.Secret{}
	}

	app.secrets[account.Name] = secret

	return secret, nil
}

// ForgetSecrets drops the memoized secrets, so that the next use reads the
// credential store again. Whoever writes to the credential store calls it.
func (app *App) ForgetSecrets() {
	app.mu.Lock()
	defer app.mu.Unlock()

	app.secrets = nil
}

// SiteManager builds a Site Manager client for a cloud account's API key.
func (app *App) SiteManager(apiKey string, cloud Cloud) sitemanager.Client {
	return app.options.newSiteManager(apiKey, cloud)
}

// networkURL computes the root URL of a controller's Network application.
func (app *App) networkURL(resolved config.Resolved, apiKey string) (string, humane.Error) {
	controller := resolved.Controller

	if resolved.Account.Type == config.AccountCloud {
		if controller.ConsoleID == "" {
			return "", humane.New(
				fmt.Sprintf("The controller %q has no console ID, so it cannot be reached through unifi.ui.com.", controller.Name),
				"Sign in again with `unifi login` and pick the console.",
				"List your consoles with `unifi consoles get`.")
		}

		return app.SiteManager(apiKey, CloudOf(controller)).ConnectorURL(controller.ConsoleID), nil
	}

	return NetworkURL(controller.Address)
}

// NetworkURL turns a controller address as a user types it ("unifi.local",
// "https://192.168.1.1") into the root URL of its Network application. An
// address that already carries a path is used as it is, which is how a
// self-hosted controller without the UniFi OS prefix is addressed.
func NetworkURL(address string) (string, humane.Error) {
	trimmed := strings.TrimRight(strings.TrimSpace(address), "/")
	if trimmed == "" {
		return "", humane.New("The controller has no address.",
			"Set one with `unifi login --address https://unifi.local`.")
	}

	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}

	parsed, parseErr := url.Parse(trimmed)
	if parseErr != nil || parsed.Host == "" {
		return "", humane.New(fmt.Sprintf("%q is not a valid controller address.", address),
			"Use a URL such as https://unifi.local or https://192.168.1.1.")
	}

	if parsed.Path == "" {
		parsed.Path = networkPrefix
	}

	return parsed.String(), nil
}

// Session connects the selected context and picks the site.
//
// The controller's sites come from the cache when they were listed in the
// last minutes, so that the first request a command makes is the one it is
// about. A cached list can be stale, and repairs itself: a site that is not
// in it is looked for on the controller before the command fails, and a site
// that was deleted and created again in the meantime is noticed by the
// returned client on its first "not found" (see unifisites).
func (app *App) Session(ctx context.Context, selection Selection) (Session, humane.Error) {
	resolved, client, connectErr := app.Connect(ctx, selection)
	if connectErr != nil {
		return Session{}, connectErr
	}

	wanted := selection.Site
	if wanted == "" {
		wanted = resolved.Context.Site
	}

	var cached []api.Site
	if app.Cache().Get(ctx, CacheSites, ControllerKey(resolved), &cached) && len(cached) > 0 {
		if site, pickErr := PickSite(cached, wanted); pickErr == nil {
			refreshing := unifisites.New(client, func(refreshCtx context.Context) ([]api.Site, humane.Error) {
				return app.fetchSites(refreshCtx, resolved, client)
			})

			return Session{Resolved: resolved, Client: refreshing, Sites: cached, Site: site}, nil
		}
	}

	sites, sitesErr := app.fetchSites(ctx, resolved, client)
	if sitesErr != nil {
		return Session{}, humane.Wrap(sitesErr,
			fmt.Sprintf("The sites of the controller %q could not be listed.", resolved.Controller.Name),
			"Check that the controller is reachable and the API key is valid.",
			"Inspect the context with `unifi ctx describe`.",
			fmt.Sprintf("Details are in the log: %s", app.options.paths.LogFile))
	}

	site, pickErr := PickSite(sites, wanted)
	if pickErr != nil {
		return Session{}, pickErr
	}

	return Session{Resolved: resolved, Client: client, Sites: sites, Site: site}, nil
}

// PickSite selects a site by name, internal reference or ID. An empty name
// selects the only site, or the one named "Default".
func PickSite(sites []api.Site, name string) (api.Site, humane.Error) {
	names := make([]string, 0, len(sites))
	for _, site := range sites {
		names = append(names, site.Name)
	}

	if len(sites) == 0 {
		return api.Site{}, humane.New("The controller reports no sites for this API key.",
			"Check the key's permissions in the controller's settings.")
	}

	if name == "" {
		if len(sites) == 1 {
			return sites[0], nil
		}

		index := slices.IndexFunc(sites, func(site api.Site) bool {
			return strings.EqualFold(site.Name, defaultSiteName) || site.InternalReference == "default"
		})
		if index >= 0 {
			return sites[index], nil
		}

		return api.Site{}, humane.New("The controller has several sites and none is selected.",
			"Pass `--site <name>`.",
			"Set a default with `unifi ctx set --site <name>`.",
			fmt.Sprintf("Available sites: %s.", strings.Join(names, ", ")))
	}

	index := slices.IndexFunc(sites, func(site api.Site) bool {
		return strings.EqualFold(site.Name, name) || strings.EqualFold(site.InternalReference, name) || site.ID == name
	})
	if index < 0 {
		return api.Site{}, humane.New(fmt.Sprintf("The site %q does not exist on this controller.", name),
			fmt.Sprintf("Available sites: %s.", strings.Join(names, ", ")),
			"List them with `unifi sites get`.")
	}

	return sites[index], nil
}
