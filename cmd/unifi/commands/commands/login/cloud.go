package login

import (
	"context"
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/client/sitemanager"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	loginview "github.com/spechtlabs/unifi-cli/pkg/tui/views/login"
)

// allConsolesLabel is the wizard's choice that sets up every console.
const allConsolesLabel = "All consoles"

// cloud signs in through unifi.ui.com: it checks the Site Manager API key by
// listing the account's consoles, picks the consoles and their default
// sites, and saves one context per console.
func (session *signIn) cloud(ctx context.Context) (loginview.Result, humane.Error) {
	mode := loginview.ModeCloud
	identity := identity{}

	if session.values.sso {
		mode = loginview.ModeSSO

		signedIn, ssoErr := session.sso(ctx)
		if ssoErr != nil {
			return loginview.Result{}, ssoErr
		}

		identity = signedIn
	}

	key, consoles, keyErr := session.cloudKey(ctx, identity.apiKey)
	if keyErr != nil {
		return loginview.Result{}, keyErr
	}

	chosen, pickErr := session.pickConsoles(ctx, consoles)
	if pickErr != nil {
		return loginview.Result{}, pickErr
	}

	manager := session.cfg.application.SiteManager(key, session.cloudServices())
	plans := make([]plan, 0, len(chosen))

	for _, console := range chosen {
		planned, planErr := session.planConsole(ctx, manager, key, console, len(chosen) == 1)
		if planErr != nil {
			return loginview.Result{}, planErr
		}

		plans = append(plans, planned)
	}

	return session.save(ctx, setup{
		mode:    mode,
		account: cloudAccount(identity),
		secret:  credential.Secret{APIKey: key, Cookie: session.sessionToStore(identity)},
		plans:   plans,
	})
}

// sessionToStore returns the UI session to keep next to the API key: the
// one of the sign-in that created the key, because `unifi logout` needs it
// to revoke that key, and nothing otherwise. --no-store-session keeps
// nothing; logout then asks to sign in again.
func (session *signIn) sessionToStore(signedIn identity) string {
	if signedIn.key.ID == "" || session.values.noSession {
		return ""
	}

	return signedIn.cookie
}

// cloudAccount builds the account entry of a cloud sign-in. For a key the
// sign-in created itself it records what identifies the key in the UI
// account, so that `unifi logout` can offer to revoke it. None of it is
// secret.
func cloudAccount(signedIn identity) appconfig.Account {
	account := appconfig.Account{Type: appconfig.AccountCloud, Email: signedIn.email}

	if signedIn.key.ID == "" {
		return account
	}

	account.KeyID = signedIn.key.ID
	account.KeyName = signedIn.key.Name
	account.CreatedBySSO = true

	if !signedIn.key.ExpiresAt.IsZero() {
		expiresAt := signedIn.key.ExpiresAt.UTC()
		account.KeyExpiresAt = &expiresAt
	}

	return account
}

// cloudKey finds a Site Manager API key that works and returns it with the
// consoles it can see. A key typed into the wizard that is rejected is asked
// for again.
func (session *signIn) cloudKey(ctx context.Context, created string) (string, []api.Console, humane.Error) {
	for attempt := 1; ; attempt++ {
		key, source := created, keyGiven

		if key == "" {
			found, foundSource, keyErr := session.apiKey(ctx, loginview.ModeCloud)
			if keyErr != nil {
				return "", nil, keyErr
			}

			key, source = found, foundSource
		}

		callCtx, cancel := context.WithTimeout(ctx, validationTimeout)
		consoles, consolesErr := session.cfg.application.SiteManager(key, session.cloudServices()).Consoles(callCtx)

		cancel()

		if consolesErr == nil {
			session.progressf("The API key works: it can see %s.", format.Plural(len(consoles), "console", "consoles"))

			return key, consoles, nil
		}

		if source != keyAsked || !rejected(consolesErr) || attempt >= maxAttempts {
			return "", nil, signInFailure(consolesErr, "The API key could not be verified with the UniFi Site Manager.",
				"Check that the key was copied completely from "+loginview.CloudKeysURL+".",
				"A key created on a console (Settings → Control Plane → Integrations) is a local key: sign in with `unifi login --local --address <console>`.")
		}

		session.warn(humane.New("The Site Manager did not accept this API key.",
			"Check that it was copied completely, then paste it again."))
	}
}

// pickConsoles chooses the consoles to set up: all of them, the one named by
// --console, the only one, or the wizard's choice.
func (session *signIn) pickConsoles(ctx context.Context, consoles []api.Console) ([]api.Console, humane.Error) {
	names := make([]string, 0, len(consoles))
	for _, console := range consoles {
		names = append(names, console.Name)
	}

	switch {
	case len(consoles) == 0:
		return nil, humane.New("The UI account behind this API key has no consoles.",
			"Check at "+loginview.CloudURL+" that the account owns or was invited to a console.",
			"For a self-hosted controller that is not linked to a UI account, sign in with `unifi login --local --address <controller>`.")
	case session.values.allConsoles:
		return consoles, nil
	case session.values.console != "":
		return findConsole(consoles, session.values.console, names)
	case len(consoles) == 1:
		return consoles, nil
	case !session.interactive():
		return nil, humane.New(
			fmt.Sprintf("The account has %d consoles, and no terminal is attached to ask which one to use.", len(consoles)),
			"Pass `--"+flagConsole+" <name>` to pick one.",
			"Or pass `--"+flagAllConsoles+"` to create a context for each of them.",
			fmt.Sprintf("Available consoles: %s.", strings.Join(names, ", ")))
	}

	request := support.SelectRequest{
		Title:       questionConsole,
		Description: []string{"Each console gets its own context. Add more later by running `unifi login` again."},
	}

	for _, console := range consoles {
		request.Choices = append(request.Choices, support.Choice{Label: console.Name, Detail: describeConsole(console)})
	}

	request.Choices = append(request.Choices, support.Choice{
		Label:  allConsolesLabel,
		Detail: fmt.Sprintf("one context for each of the %d consoles", len(consoles)),
	})

	chosen, askErr := session.prompter.Select(ctx, request)
	if askErr != nil {
		return nil, askErr
	}

	if chosen == len(consoles) {
		return consoles, nil
	}

	return consoles[chosen : chosen+1], nil
}

// findConsole resolves --console by name or ID.
func findConsole(consoles []api.Console, wanted string, names []string) ([]api.Console, humane.Error) {
	for index, console := range consoles {
		if strings.EqualFold(console.Name, wanted) || console.ID == wanted || slug(console.Name) == slug(wanted) {
			return consoles[index : index+1], nil
		}
	}

	return nil, humane.New(fmt.Sprintf("The account has no console named %q.", wanted),
		fmt.Sprintf("Available consoles: %s.", strings.Join(names, ", ")),
		"Pass one of them, or its ID, with `--"+flagConsole+"`.")
}

// describeConsole summarizes a console for the wizard's list.
func describeConsole(console api.Console) string {
	state := "online"
	if !console.Online {
		state = "offline"
	}

	parts := []string{}
	if console.Model != "" {
		parts = append(parts, console.Model)
	}

	return strings.Join(append(parts, state), " · ")
}

// cloudServices tells how the cloud services are reached: the production cloud, or
// the one at --cloud-address, which may run with a self-signed certificate.
func (session *signIn) cloudServices() app.Cloud {
	return app.Cloud{
		Address:               session.values.cloudAddress,
		InsecureSkipTLSVerify: session.values.cloudAddress != "" && session.values.insecure,
		CAFile:                session.cloudCAFile(),
	}
}

// cloudCAFile returns the certificate authority of the cloud at
// --cloud-address. The production cloud is verified with the system's
// authorities, so --ca-file does not apply to it.
func (session *signIn) cloudCAFile() string {
	if session.values.cloudAddress == "" {
		return ""
	}

	return session.values.caFile
}

// planConsole checks that a console answers through the cloud connector and
// chooses its default site. When several consoles are set up at once, one
// that cannot be reached still gets a context, without a default site, so
// that an offline console does not block the others.
func (session *signIn) planConsole(ctx context.Context, manager sitemanager.Client, key string, console api.Console, only bool) (plan, humane.Error) {
	planned := plan{
		hint:   slug(console.Name),
		target: console.Name,
		controller: appconfig.Controller{
			ConsoleID:             console.ID,
			CloudAddress:          session.values.cloudAddress,
			InsecureSkipTLSVerify: session.cloudServices().InsecureSkipTLSVerify,
			CAFile:                session.cloudCAFile(),
		},
	}

	sites, sitesErr := session.sites(ctx, app.Connection{
		BaseURL:               manager.ConnectorURL(console.ID),
		APIKey:                key,
		InsecureSkipTLSVerify: session.cloudServices().InsecureSkipTLSVerify,
		CAFile:                session.cloudCAFile(),
	})
	if sitesErr != nil {
		if !only {
			session.warn(signInFailure(sitesErr, fmt.Sprintf("The console %q did not answer, so its context has no default site yet.", console.Name),
				"Set one when the console is back online with `unifi sites use <site> --context <context>`."))

			return planned, nil
		}

		return plan{}, signInFailure(sitesErr, fmt.Sprintf("The console %q could not be reached through the cloud.", console.Name),
			"Check at "+loginview.CloudURL+" that the console is online and runs UniFi Network 9.0 or newer.",
			"If you are on the console's network, sign in directly with `unifi login --local --address <console>`.")
	}

	site, siteErr := session.pickSite(ctx, sites, console.Name, only)
	if siteErr != nil {
		if !only {
			return planned, nil
		}

		return plan{}, siteErr
	}

	planned.site = site.Name
	session.progressf("%s answers. Default site: %s.", console.Name, site.Name)

	return planned, nil
}
