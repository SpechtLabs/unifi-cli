// Package portprofiles implements the `unifi port-profiles` subject: switch port profiles.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package portprofiles

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi port-profiles` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindPortProfile)

	cmd := support.Structural(&cobra.Command{
		Use:     "port-profiles",
		Aliases: []string{"port-profile"},
		Short:   "Manage switch port profiles",
		Long: "Manage switch port profiles: reusable settings for a switch port, such as\n" +
			"its native network, the tagged VLANs it carries and its PoE mode. Assign a\n" +
			"profile to a port with `unifi ports set`.\n" +
			"\n" +
			"This kind is served by the controller's internal API.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
