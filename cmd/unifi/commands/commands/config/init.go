package config

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
)

// initConfig holds the flags of `unifi config init`.
type initConfig struct {
	force bool
}

// initResult is the structured result of `unifi config init`.
type initResult struct {
	// Status is "ok".
	Status string `json:"status" yaml:"status"`

	// Path is the file that was written.
	Path string `json:"path" yaml:"path"`

	// Overwritten reports whether an existing file was replaced.
	Overwritten bool `json:"overwritten" yaml:"overwritten"`
}

// newInitCommand returns `unifi config init`.
func newInitCommand(opts *options) *cobra.Command {
	cfg := &initConfig{}

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Write a commented starter configuration",
		Long: "Write a starter configuration in which every preference is present and\n" +
			"explained by a comment, including the default dashboard layout, as a\n" +
			"base for editing by hand.\n\n" +
			"An existing configuration file is left alone unless `--force` is given.\n" +
			"With `--force` the file is rewritten in the commented form; your accounts,\n" +
			"controllers, contexts and preference values are carried over, comments\n" +
			"you added yourself are not.",
		Example: "  unifi config init\n" +
			"  unifi config init --force\n" +
			"  unifi config init && unifi config edit",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runInit(cmd, opts, cfg)
		},
	}

	cmd.Flags().BoolVar(&cfg.force, "force", false, "rewrite an existing configuration file")

	return cmd
}

// runInit writes the starter configuration.
func runInit(cmd *cobra.Command, opts *options, cfg *initConfig) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	path := opts.configFile

	_, existed, readErr := readConfig(path)
	if readErr != nil && !cfg.force {
		return readErr
	}

	if existed && !cfg.force {
		return humane.New(fmt.Sprintf("The configuration file %s already exists.", path),
			"Change it with `unifi config edit` or `unifi config set`.",
			"Rewrite it in the commented starter form with `unifi config init --force`; your contexts and preferences are kept.")
	}

	file, loadErr := opts.application.Config(scope.Context())
	if loadErr != nil {
		if !cfg.force {
			return loadErr
		}

		scope.Note(notice.Warning(scope.Theme, "The existing configuration could not be loaded, so the defaults are written.",
			loadErr.Error()).Render(scope.Width))

		file = currentOrDefault(scope.Context(), opts.application)
	}

	if writeErr := support.ReplaceFile(path, []byte(starter(file))); writeErr != nil {
		return writeErr
	}

	result := initResult{Status: "ok", Path: path, Overwritten: existed}

	return scope.Success(result, fmt.Sprintf("Wrote the starter configuration to %s.", path),
		"Edit it with `unifi config edit`.",
		"Sign in with `unifi login` to add your first context.")
}
