// Package clients implements the `unifi vpn clients` subject: VPN client tunnels.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package clients

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi vpn clients` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindVPNClient)

	cmd := support.Structural(&cobra.Command{
		Use:     "clients",
		Aliases: []string{"client"},
		Short:   "Manage VPN client tunnels",
		Long: "Manage VPN client tunnels: connections the gateway itself dials out with,\n" +
			"for example to a privacy VPN provider. Traffic routes (`unifi traffic\n" +
			"routes`) send selected traffic through them.\n" +
			"\n" +
			"This kind is served by the controller's internal API.",
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
