package support

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
)

// EditableConfig loads the configuration as a copy whose lists of accounts,
// controllers and contexts can be edited without touching the loaded one.
// Save the result with App.SaveConfig.
func EditableConfig(ctx context.Context, application *app.App) (config.File, humane.Error) {
	file, loadErr := application.Config(ctx)
	if loadErr != nil {
		return config.File{}, loadErr
	}

	file.Accounts = slices.Clone(file.Accounts)
	file.Controllers = slices.Clone(file.Controllers)
	file.Contexts = slices.Clone(file.Contexts)

	return file, nil
}

// Removal is the outcome of removing contexts.
type Removal struct {
	// Contexts names the removed contexts.
	Contexts []string `json:"contexts" yaml:"contexts"`

	// Accounts names the accounts that no context uses anymore and that were
	// removed together with their stored API key.
	Accounts []string `json:"accounts" yaml:"accounts"`

	// KeptSecrets names the removed accounts whose API key could not be
	// deleted from the credential store and is still on this machine.
	KeptSecrets []string `json:"keptSecrets,omitempty" yaml:"keptSecrets,omitempty"`

	// CurrentContext is the current context after the removal, empty when
	// the current one was removed.
	CurrentContext string `json:"currentContext" yaml:"currentContext"`
}

// RemoveContexts deletes contexts from the configuration and saves it.
// Accounts and controllers no other context uses go with them, and so do the
// API keys of those accounts in the credential store. `unifi logout` and
// `unifi ctx delete` share it.
//
// Once the configuration is saved the removal has happened. A key that then
// cannot be deleted from the credential store does not stop the others from
// being deleted: RemoveContexts returns what it did together with an error
// that names the keys left behind, and callers report both.
func RemoveContexts(ctx context.Context, application *app.App, names []string) (Removal, humane.Error) {
	file, loadErr := EditableConfig(ctx, application)
	if loadErr != nil {
		return Removal{}, loadErr
	}

	removal := Removal{Contexts: []string{}, Accounts: []string{}}
	before := slices.Clone(file.Controllers)

	for _, name := range names {
		accounts, existed := file.DeleteContext(name)
		if !existed {
			return Removal{}, humane.New(fmt.Sprintf("Context %q does not exist.", name),
				"List your contexts with `unifi ctx get`.")
		}

		removal.Contexts = append(removal.Contexts, name)
		removal.Accounts = append(removal.Accounts, accounts...)
	}

	if saveErr := application.SaveConfig(ctx, file); saveErr != nil {
		return Removal{}, saveErr
	}

	removal.CurrentContext = file.CurrentContext

	// A certificate that was pinned for a controller goes with it. A
	// leftover file is harmless, so a failure is only logged.
	for _, leftover := range RemoveOrphanPins(PinDirectory(application), before, file.Controllers) {
		application.Logger().Warn("a pinned certificate could not be removed", "file", leftover)
	}

	// The configuration is saved: from here on nothing is undone. Every key
	// is attempted, and the ones that could not be removed are reported
	// together, so that one stubborn keychain entry does not hide the rest.
	removed := make([]string, 0, len(removal.Accounts))

	var firstFailure humane.Error

	for _, account := range removal.Accounts {
		deleteErr := application.Credentials().Delete(ctx, account)
		if deleteErr == nil || credential.IsNotFound(deleteErr) {
			removed = append(removed, account)

			continue
		}

		removal.KeptSecrets = append(removal.KeptSecrets, account)

		if firstFailure == nil {
			firstFailure = deleteErr
		}
	}

	removal.Accounts = removed
	application.ForgetSecrets()

	if firstFailure != nil {
		return removal, humane.Wrap(firstFailure,
			fmt.Sprintf("The %s removed, but the API %s of %s could not be deleted from the credential store.",
				contextsWere(len(removal.Contexts)), keysOf(len(removal.KeptSecrets)), quotedList(removal.KeptSecrets)),
			"Remove the \"unifi-cli\" entries for these accounts from your OS keychain by hand.",
			"Until then the keys stay on this machine; revoke them where they were created if that is a concern.")
	}

	return removal, nil
}

// pinDirectoryName is the directory of pinned certificates below the
// configuration directory.
const pinDirectoryName = "certs"

// PinDirectory is where `unifi login --pin-certificate` keeps the
// certificates it pinned: "certs" in the configuration directory.
func PinDirectory(application *app.App) string {
	return filepath.Join(application.Paths().ConfigDir, pinDirectoryName)
}

// RemoveOrphanPins deletes the pinned certificates of controllers that were
// removed from the configuration: every certificate file of a controller in
// before that is not in after anymore, provided the file lies directly in
// the pin directory and no remaining controller uses it. A certificate the
// user passed with --ca-file lives elsewhere and is never touched. It
// returns the files that could not be deleted.
func RemoveOrphanPins(directory string, before, after []config.Controller) []string {
	inUse := make(map[string]bool, len(after))
	remaining := make(map[string]bool, len(after))

	for _, controller := range after {
		remaining[controller.Name] = true

		if controller.CAFile != "" {
			inUse[filepath.Clean(controller.CAFile)] = true
		}
	}

	failed := []string{}

	for _, controller := range before {
		pin := filepath.Clean(controller.CAFile)
		if remaining[controller.Name] || controller.CAFile == "" || inUse[pin] || filepath.Dir(pin) != filepath.Clean(directory) {
			continue
		}

		if removeErr := os.Remove(pin); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			failed = append(failed, pin)
		}
	}

	return failed
}

// contextsWere phrases how many contexts were removed.
func contextsWere(count int) string {
	if count == 1 {
		return "context was"
	}

	return "contexts were"
}

// keysOf phrases how many keys are meant.
func keysOf(count int) string {
	if count == 1 {
		return "key"
	}

	return "keys"
}

// quotedList lists account names for a message, as in `"a", "b" and "c"`.
func quotedList(names []string) string {
	quotedNames := make([]string, 0, len(names))
	for _, name := range names {
		quotedNames = append(quotedNames, fmt.Sprintf("%q", name))
	}

	if len(quotedNames) < 2 {
		return "the account " + strings.Join(quotedNames, "")
	}

	return "the accounts " + strings.Join(quotedNames[:len(quotedNames)-1], ", ") + " and " + quotedNames[len(quotedNames)-1]
}

// RemovalHints tells what a removal means for the user's next command.
func RemovalHints(removal Removal) []string {
	hints := []string{}

	for _, account := range removal.Accounts {
		hints = append(hints, fmt.Sprintf("Removed the API key of the account %q from the credential store.", account))
	}

	for _, account := range removal.KeptSecrets {
		hints = append(hints, fmt.Sprintf("The API key of the account %q is still in the credential store.", account))
	}

	if removal.CurrentContext == "" {
		hints = append(hints, "No context is selected now: pick one with `unifi ctx use`, or sign in with `unifi login`.")
	}

	return hints
}

// CredentialBackend names the credential store backend that holds an
// account's API key, or "" when none does.
func CredentialBackend(ctx context.Context, application *app.App, account string) string {
	store := application.Credentials()

	if locator, canLocate := store.(interface {
		Locate(ctx context.Context, account string) (credential.Secret, string, humane.Error)
	}); canLocate {
		_, backend, locateErr := locator.Locate(ctx, account)
		if locateErr != nil {
			return ""
		}

		return backend
	}

	if _, getErr := store.Get(ctx, account); getErr != nil {
		return ""
	}

	return store.Name()
}

// StoreSecret keeps an account's secret in the credential store and returns
// the name of the backend that accepted it.
func StoreSecret(ctx context.Context, application *app.App, account string, secret credential.Secret) (string, humane.Error) {
	store := application.Credentials()

	// The application remembers the secrets it read; what is stored now
	// replaces them.
	defer application.ForgetSecrets()

	if putter, canPut := store.(interface {
		Put(ctx context.Context, account string, secret credential.Secret) (string, humane.Error)
	}); canPut {
		return putter.Put(ctx, account, secret)
	}

	if setErr := store.Set(ctx, account, secret); setErr != nil {
		return "", setErr
	}

	return store.Name(), nil
}
