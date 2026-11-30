package login

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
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

	// pinned is the file of the certificate that was pinned for the
	// controller during the sign-in, empty when none was.
	pinned string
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

	// A sign-in with e-mail and password belongs to one UI account. When
	// this machine already has an account entry for that e-mail, the new key
	// goes there: every context of the account keeps working with it, and
	// signing in again does not pile up account entries.
	planned.account.Name = signedInBefore(file, planned.account)
	if planned.account.Name == "" {
		planned.account.Name = unique(accountBase, func(candidate string) bool {
			_, exists := file.Account(candidate)

			return exists
		})
	}

	// Nothing the user has is touched until the new sign-in is complete:
	// first the new key, then the configuration, and only when both are in
	// place the leftovers of a context this sign-in replaced.
	previous, hadPrevious := session.currentSecret(ctx, planned.account.Name)

	backend, storeErr := support.StoreSecret(ctx, application, planned.account.Name, planned.secret)
	if storeErr != nil {
		session.discardPin()

		return loginview.Result{}, humane.Wrap(storeErr, "The API key could not be stored, so nothing was changed.",
			"Check that your OS keychain is unlocked.",
			fmt.Sprintf("On a machine without a keychain the key goes to %s; check that the directory is writable.", application.Paths().CredentialsFile))
	}

	file.SetAccount(planned.account)

	if placeErr := session.place(&file, planned, names); placeErr != nil {
		return loginview.Result{}, session.undo(ctx, planned.account.Name, previous, hadPrevious, placeErr)
	}

	if !session.values.noSwitch || file.CurrentContext == "" && replaced.current {
		file.CurrentContext = names[0]
	}

	if saveErr := application.SaveConfig(ctx, file); saveErr != nil {
		return loginview.Result{}, session.undo(ctx, planned.account.Name, previous, hadPrevious, saveErr)
	}

	// The sign-in is saved. The keys of accounts that only the replaced
	// context used are of no use anymore; failing to delete one leaves a
	// stale entry in the credential store and nothing worse.
	for _, orphan := range replaced.accounts {
		if orphan == planned.account.Name {
			continue
		}

		if deleteErr := application.Credentials().Delete(ctx, orphan); deleteErr != nil && !credential.IsNotFound(deleteErr) {
			application.Logger().Warn("stale API key could not be deleted", "account", orphan, "error", deleteErr.Error())
		}
	}

	return summarize(file, planned, names, backend), nil
}

// summarize reports what a sign-in set up.
func summarize(file appconfig.File, planned setup, names []string, backend string) loginview.Result {
	result := loginview.Result{
		Mode:            planned.mode,
		Account:         planned.account.Name,
		CredentialStore: backend,
		SessionStored:   planned.secret.Cookie != "",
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

	return result
}

// place puts the controllers and contexts of a sign-in into the
// configuration, and the certificates that were pinned for them into place.
func (session *signIn) place(file *appconfig.File, planned setup, names []string) humane.Error {
	for index, entry := range planned.plans {
		controller := entry.controller
		controller.Name = unique(names[index], func(candidate string) bool {
			_, exists := file.Controller(candidate)

			return exists
		})

		if entry.pinned != "" {
			pinned, pinErr := session.keepPin(entry.pinned, controller.Name)
			if pinErr != nil {
				return pinErr
			}

			controller.CAFile = pinned
		}

		file.SetController(controller)
		file.SetContext(appconfig.Context{Name: names[index], Account: planned.account.Name, Controller: controller.Name, Site: entry.site})
	}

	return nil
}

// signedInBefore names the account entry an earlier sign-in with e-mail and
// password made for the same UI account, or "" when there is none.
func signedInBefore(file appconfig.File, account appconfig.Account) string {
	if !account.CreatedBySSO || account.Email == "" {
		return ""
	}

	for _, existing := range file.Accounts {
		if existing.CreatedBySSO && existing.Type == account.Type && strings.EqualFold(existing.Email, account.Email) {
			return existing.Name
		}
	}

	return ""
}

// currentSecret returns what the credential store holds for an account
// before the sign-in replaces it, so that it can be put back.
func (session *signIn) currentSecret(ctx context.Context, account string) (credential.Secret, bool) {
	secret, getErr := session.cfg.application.Credentials().Get(ctx, account)

	return secret, getErr == nil
}

// undo takes back the stored key after a later step of the sign-in failed,
// and reports the failure together with the state things are in now: either
// exactly as before, or, when taking back failed too, with what is left
// behind.
func (session *signIn) undo(ctx context.Context, account string, previous credential.Secret, hadPrevious bool, cause humane.Error) humane.Error {
	application := session.cfg.application
	session.discardPin()

	var undoErr humane.Error

	if hadPrevious {
		_, undoErr = support.StoreSecret(ctx, application, account, previous)
	} else if deleteErr := application.Credentials().Delete(ctx, account); deleteErr != nil && !credential.IsNotFound(deleteErr) {
		undoErr = deleteErr
	}

	application.ForgetSecrets()

	if undoErr != nil {
		application.Logger().Warn("the stored key could not be taken back", "account", account, "error", undoErr.Error())

		return humane.Wrap(cause,
			fmt.Sprintf("The configuration could not be saved. The new API key is in the credential store under the account %q, and your existing contexts are unchanged.", account),
			fmt.Sprintf("Check that %s is writable, then run `unifi login` again; it replaces the stored key.", application.ConfigLocation()))
	}

	return humane.Wrap(cause, "The configuration could not be saved, so nothing was changed: your existing contexts and their keys are as they were.",
		fmt.Sprintf("Check that %s is writable, then run `unifi login` again.", application.ConfigLocation()))
}

// keepPin moves a certificate that was pinned during the sign-in to its
// place: <certificates>/<controller>.pem.
func (session *signIn) keepPin(pending, controller string) (string, humane.Error) {
	final := filepath.Join(session.cfg.certificateDir, controller+".pem")

	if renameErr := os.Rename(pending, final); renameErr != nil {
		return "", humane.Wrap(renameErr, "The pinned certificate could not be put in place.",
			fmt.Sprintf("Check that the directory %q is writable.", session.cfg.certificateDir))
	}

	session.pinned = ""

	return final, nil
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

// unique returns base, or base with the lowest number from 2 that is not
// taken. The number follows a dash, or the separator when one is given.
func unique(base string, taken func(candidate string) bool, separator ...string) string {
	if base == "" {
		base = fallbackName
	}

	joint := "-"
	if len(separator) > 0 {
		joint = separator[0]
	}

	candidate := base
	for suffix := 2; taken(candidate); suffix++ {
		candidate = fmt.Sprintf("%s%s%d", base, joint, suffix)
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
