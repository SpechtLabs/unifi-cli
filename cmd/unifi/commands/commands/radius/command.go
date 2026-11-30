// Package radius implements the `unifi radius` subject: RADIUS profiles.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package radius

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi radius` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindRadiusProfile)

	cmd := support.Structural(&cobra.Command{
		Use:     "radius",
		Aliases: []string{"radius-profiles"},
		Short:   "Manage RADIUS profiles",
		Long: "Manage RADIUS profiles: the authentication and accounting servers that\n" +
			"enterprise WiFi, 802.1X port security and VPN servers ask, as found under\n" +
			"Settings > Profiles > RADIUS.\n" +
			"\n" +
			"Server lists carry shared secrets and are nested objects; write them with\n" +
			"`edit`, or in a manifest for `unifi apply`.\n" +
			"\n" +
			"This kind is served by the controller's internal API.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
