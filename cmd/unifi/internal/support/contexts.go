package support

import (
	"context"
	"fmt"
	"slices"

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

	// CurrentContext is the current context after the removal, empty when
	// the current one was removed.
	CurrentContext string `json:"currentContext" yaml:"currentContext"`
}

// RemoveContexts deletes contexts from the configuration and saves it.
// Accounts and controllers no other context uses go with them, and so do the
// API keys of those accounts in the credential store. `unifi logout` and
// `unifi ctx delete` share it.
func RemoveContexts(ctx context.Context, application *app.App, names []string) (Removal, humane.Error) {
	file, loadErr := EditableConfig(ctx, application)
	if loadErr != nil {
		return Removal{}, loadErr
	}

	removal := Removal{Contexts: []string{}, Accounts: []string{}}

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

	for _, account := range removal.Accounts {
		deleteErr := application.Credentials().Delete(ctx, account)
		if deleteErr != nil && !credential.IsNotFound(deleteErr) {
			return Removal{}, humane.Wrap(deleteErr,
				fmt.Sprintf("The context was removed, but the API key of the account %q could not be deleted from the credential store.", account),
				"Remove the entry \"unifi-cli\" for this account from your OS keychain by hand.")
		}
	}

	removal.CurrentContext = file.CurrentContext

	return removal, nil
}

// RemovalHints tells what a removal means for the user's next command.
func RemovalHints(removal Removal) []string {
	hints := []string{}

	for _, account := range removal.Accounts {
		hints = append(hints, fmt.Sprintf("Removed the API key of the account %q from the credential store.", account))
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
