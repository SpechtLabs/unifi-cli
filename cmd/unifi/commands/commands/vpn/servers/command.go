// Package servers implements the `unifi vpn servers` subject: VPN servers.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package servers

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi vpn servers` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindVPNServer)

	cmd := support.Structural(&cobra.Command{
		Use:     "servers",
		Aliases: []string{"server"},
		Short:   "Manage VPN servers",
		Long: "Manage VPN servers: WireGuard, OpenVPN and L2TP servers that remote users\n" +
			"connect to, each with its own client subnet and listening port.\n" +
			"\n" +
			"Keys and user credentials are never passed as flags; set them with `edit`,\n" +
			"or from a manifest with `unifi apply`.\n" +
			"\n" +
			"This kind is served by the controller's internal API.",
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
