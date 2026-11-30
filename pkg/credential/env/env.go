// Package env implements a read-only credential.Store backed by the
// UNIFI_API_KEY environment variable. When the variable is set it answers
// for every account, which is what CI pipelines and containers want.
package env

import (
	"context"
	"fmt"
	"os"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/credential"
)

const (
	// Name is the backend name of the store.
	Name = "env"

	// Variable is the environment variable that holds the API key.
	Variable = "UNIFI_API_KEY"
)

// LookupFunc looks an environment variable up, like os.LookupEnv.
type LookupFunc func(key string) (string, bool)

// options holds the dependencies of a Store.
type options struct {
	lookup LookupFunc
}

// Option configures a Store.
type Option func(*options)

// WithLookup replaces os.LookupEnv, so tests do not depend on the process
// environment.
func WithLookup(lookup LookupFunc) Option {
	return func(options *options) { options.lookup = lookup }
}

// resolveOptions applies the option functions and fills production defaults.
func resolveOptions(optionFunctions []Option) options {
	resolved := options{}

	for _, optionFunction := range optionFunctions {
		if optionFunction != nil {
			optionFunction(&resolved)
		}
	}

	if resolved.lookup == nil {
		resolved.lookup = os.LookupEnv
	}

	return resolved
}

// Store reads the API key from the environment.
type Store struct {
	lookup LookupFunc
}

var _ credential.Store = (*Store)(nil)

// New returns a Store that reads the Variable environment variable.
func New(options ...Option) *Store {
	resolved := resolveOptions(options)

	return &Store{lookup: resolved.lookup}
}

// Name implements credential.Store.
func (store *Store) Name() string { return Name }

// ReadOnly reports that the store never accepts a write. A chain of stores
// lets the secret of a read-only store win over every stored one.
func (store *Store) ReadOnly() bool { return true }

// Get implements credential.Store. The key in the environment wins for any
// account; an unset or blank variable is a NotFoundError.
func (store *Store) Get(_ context.Context, account string) (credential.Secret, humane.Error) {
	value, _ := store.lookup(Variable)

	apiKey := strings.TrimSpace(value)
	if apiKey == "" {
		return credential.Secret{}, humane.Wrap(
			credential.NotFoundError{Account: account},
			fmt.Sprintf("The environment variable %s is not set.", Variable),
			fmt.Sprintf("Export %s with an API key, or run `unifi login` to store one.", Variable),
		)
	}

	return credential.Secret{APIKey: apiKey}, nil
}

// Set implements credential.Store. It always fails with a ReadOnlyError.
func (store *Store) Set(_ context.Context, _ string, _ credential.Secret) humane.Error {
	return store.readOnly("stored in")
}

// Delete implements credential.Store. It always fails with a ReadOnlyError.
func (store *Store) Delete(_ context.Context, _ string) humane.Error {
	return store.readOnly("deleted from")
}

// readOnly builds the failure of a write attempt.
func (store *Store) readOnly(verb string) humane.Error {
	return humane.Wrap(
		credential.ReadOnlyError{Store: Name},
		fmt.Sprintf("Credentials cannot be %s the environment.", verb),
		fmt.Sprintf("Change or unset %s in your shell or CI configuration instead.", Variable),
		"Run `unifi login` to store credentials in the OS keychain, or `UNIFI_CREDENTIAL_STORE=file unifi login` to keep them in a file.",
	)
}
