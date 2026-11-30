// Package resources implements the `unifi resources` subject: the catalog of
// configuration kinds unifi-cli manages, like `kubectl api-resources`.
//
//	command.go  the structural subject command
//	options.go  the collaborators shared by every verb
//	get.go      `unifi resources get [kind]`
package resources

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the `unifi resources` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:     "resources",
		Aliases: []string{"api-resources", "kinds"},
		Short:   "List the configuration kinds unifi can manage",
		Long: "List the configuration kinds unifi can manage: the names manifests use\n" +
			"in their `kind` field, the command that manages each kind, and whether the\n" +
			"kind is served by the official Network API or by the controller's internal\n" +
			"API, whose shape can change between UniFi Network versions.",
		GroupID: support.GroupConfig,
	})

	cmd.AddCommand(newGetCommand(opts))

	return cmd
}
