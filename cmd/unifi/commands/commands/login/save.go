package login

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	loginview "github.com/spechtlabs/unifi-cli/pkg/tui/views/login"
)

// fallbackName names a context whose console has no usable name.
const fallbackName = "unifi"

// sharedAccountName names the account several consoles are set up under at
// once.
const sharedAccountName = "ui"

// plan is one context a sign-in is about to create.
type plan struct {
	// hint is the context name derived from the console or the host.
	hint string

	// target is what the context points at, for messages.
	target string

	// site is the context's default site, empty when none could be chosen.
	site string

	// controller is the controller entry, still without a name.
	controller appconfig.Controller
}

// setup is everything a sign-in is about to save.
type setup struct {
	mode    loginview.Mode
	account appconfig.Account
	secret  credential.Secret
	plans   []plan
}

// save stores the API key in the credential store and writes the account,
// the controllers and the contexts to the configuration.
//
// A context name derived from the console never replaces an existing
// context: it gets a numeric suffix. A name given with --name does replace
// the context of that name, which is how a context is signed in again.
func (session *signIn) save(ctx context.Context, planned setup) (loginview.Result, humane.Error) {
	application := session.cfg.application

	file, loadErr := support.EditableConfig(ctx, application)
	if loadErr != nil {
		return loginview.Result{}, loadErr
	}

	names, replaced := session.contextNames(&file, planned.plans)

	accountBase := names[0]
	if len(names) > 1 {
		accountBase = sharedAccountName
	}

	planned.account.Name = unique(accountBase, func(candidate string) bool {
		_, exists := file.Account(candidate)

		return exists
	})

	for _, orphan := range replaced.accounts {
		if deleteErr := application.Credentials().Delete(ctx, orphan); deleteErr != nil && !credential.IsNotFound(deleteErr) {
			application.Logger().Warn("stale API key could not be deleted", "account", orphan, "error", deleteErr.Error())
		}
	}

	backend, storeErr := support.StoreSecret(ctx, application, planned.account.Name, planned.secret)
	if storeErr != nil {
		return loginview.Result{}, humane.Wrap(storeErr, "The API key could not be stored, so nothing was set up.",
			"Check that your OS keychain is unlocked.",
			fmt.Sprintf("On a machine without a keychain the key goes to %s; check that the directory is writable.", application.Paths().CredentialsFile))
	}

	file.SetAccount(planned.account)

	for index, entry := range planned.plans {
		controller := entry.controller
		controller.Name = unique(names[index], func(candidate string) bool {
			_, exists := file.Controller(candidate)

			return exists
		})

		file.SetController(controller)
		file.SetContext(appconfig.Context{Name: names[index], Account: planned.account.Name, Controller: controller.Name, Site: entry.site})
	}

	if !session.values.noSwitch || file.CurrentContext == "" && replaced.current {
		file.CurrentContext = names[0]
	}

	if saveErr := application.SaveConfig(ctx, file); saveErr != nil {
		return loginview.Result{}, humane.Wrap(saveErr, "The API key was stored, but the configuration could not be saved.",
			fmt.Sprintf("Check that %s is writable, then run `unifi login` again.", application.ConfigLocation()))
	}

	result := loginview.Result{
		Mode:            planned.mode,
		Account:         planned.account.Name,
		CredentialStore: backend,
		Contexts:        make([]loginview.Context, 0, len(names)),
	}

	for index, entry := range planned.plans {
		created, _ := file.Context(names[index])
		result.Contexts = append(result.Contexts, loginview.Context{
			Name:       created.Name,
			Account:    created.Account,
			Controller: created.Controller,
			Target:     entry.target,
			Site:       created.Site,
			Current:    file.CurrentContext == created.Name,
		})
	}

	return result, nil
}

// replacement tells what a sign-in under an existing name displaced.
type replacement struct {
	// accounts names the accounts no context uses anymore.
	accounts []string

	// current reports whether the replaced context was the current one.
	current bool
}

// contextNames assigns a name to every planned context. The context named by
// --name is removed from the file first, together with the account and
// controller only it used, so that signing in again does not pile up
// leftovers.
func (session *signIn) contextNames(file *appconfig.File, plans []plan) ([]string, replacement) {
	if explicit := session.values.name; explicit != "" {
		replaced := replacement{current: file.CurrentContext == explicit}
		replaced.accounts, _ = file.DeleteContext(explicit)

		return []string{explicit}, replaced
	}

	names := make([]string, 0, len(plans))

	for _, entry := range plans {
		names = append(names, unique(entry.hint, func(candidate string) bool {
			_, exists := file.Context(candidate)

			return exists || slices.Contains(names, candidate)
		}))
	}

	return names, replacement{}
}

// unique returns base, or base with the lowest numeric suffix that is not
// taken.
func unique(base string, taken func(candidate string) bool) string {
	if base == "" {
		base = fallbackName
	}

	candidate := base
	for suffix := 2; taken(candidate); suffix++ {
		candidate = fmt.Sprintf("%s-%d", base, suffix)
	}

	return candidate
}

// slug turns a display name into a context name: lower case, with every run
// of other characters replaced by one dash.
func slug(name string) string {
	var builder strings.Builder

	pendingDash := false

	for _, char := range strings.ToLower(name) {
		if !unicode.IsLetter(char) && !unicode.IsDigit(char) {
			pendingDash = builder.Len() > 0

			continue
		}

		if pendingDash {
			builder.WriteByte('-')

			pendingDash = false
		}

		builder.WriteRune(char)
	}

	return builder.String()
}
