// Package support holds the helpers every unifi command shares at the
// command boundary: the global flags, the per-invocation Scope that resolves
// output format, theme and terminal width, result and error rendering, and
// confirmation prompts.
//
//	flags.go    the global flags and their names
//	scope.go    the Scope a command's RunE starts with
//	emit.go     writing results as text, JSON or YAML
//	errors.go   rendering errors with their advice
//	confirm.go  confirmation of destructive actions
//	help.go     command groups and usage helpers
//	usage.go    humane messages for flag and argument mistakes
package support

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/output"
)

// The names of the global flags.
const (
	FlagContext     = "context"
	FlagSite        = "site"
	FlagOutput      = "output"
	FlagTheme       = "theme"
	FlagColorScheme = "color-scheme"
	FlagYes         = "yes"
	FlagNoCache     = "no-cache"
)

// The help groups of the root command.
const (
	GroupNetwork  = "network"
	GroupConfig   = "config"
	GroupMonitor  = "monitor"
	GroupSettings = "settings"
	GroupCLI      = "cli"
)

// AddGlobalFlags declares the persistent flags on the root command and makes
// flag mistakes on any command below it report through FlagError.
func AddGlobalFlags(root *cobra.Command) {
	root.SetFlagErrorFunc(func(cmd *cobra.Command, flagErr error) error {
		return FlagError(cmd, flagErr)
	})

	flags := root.PersistentFlags()
	flags.String(FlagContext, "", "context to use instead of the current one")
	flags.StringP(FlagSite, "s", "", "site to act on instead of the context's default site")
	flags.StringP(FlagOutput, "o", "", "output format: "+joinFormats()+" (table is another name for text)")
	flags.String(FlagTheme, "", "theme to render with instead of the configured one")
	flags.String(FlagColorScheme, "", "color scheme: auto, dark or light")
	flags.Bool(FlagNoCache, false, "ask the controller for everything instead of using cached answers")
}

// ColorSchemes returns the values of the --color-scheme flag.
func ColorSchemes() []string {
	return []string{string(config.SchemeAuto), string(config.SchemeDark), string(config.SchemeLight)}
}

// AddYesFlag declares --yes on a command that asks for confirmation.
func AddYesFlag(cmd *cobra.Command) {
	cmd.Flags().BoolP(FlagYes, "y", false, "do not ask for confirmation")
}

// joinFormats lists the output formats for help text.
func joinFormats() string {
	return strings.Join(output.Formats(), ", ")
}
