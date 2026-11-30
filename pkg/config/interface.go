// Package config defines unifi-cli's configuration: the accounts,
// controllers and contexts a user has set up (in the spirit of a kubeconfig)
// and their preferences for themes, output and the dashboard.
//
//	interface.go    the Store interface
//	types.go        the configuration file format
//	contexts.go     lookups and edits of accounts, controllers and contexts
//	defaults.go     the default configuration and dashboard
//	paths.go        where configuration, themes, state and logs live
//	schema.go       the JSON schemas of the configuration and theme files
//	file/           the Store backed by ~/.config/unifi-cli/config.yaml
//	mocks/          an in-memory Store for tests
package config

import (
	"context"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// Store loads and saves the configuration.
type Store interface {
	// Load returns the stored configuration. A configuration that was never
	// saved loads as Default().
	Load(ctx context.Context) (File, humane.Error)

	// Save replaces the stored configuration.
	Save(ctx context.Context, file File) humane.Error

	// Location names where the configuration is stored, for messages.
	Location() string
}
