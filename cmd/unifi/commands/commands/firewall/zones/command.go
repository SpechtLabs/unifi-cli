// Package zones implements the `unifi firewall zones` subject: firewall zones.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package zones

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi firewall zones` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindFirewallZone)

	cmd := support.Structural(&cobra.Command{
		Use:     "zones",
		Aliases: []string{"zone"},
		Short:   "Manage firewall zones",
		Long: "Manage firewall zones: named groups of networks that firewall policies\n" +
			"refer to as source and destination.\n" +
			"\n" +
			"The zones Internal, External, Gateway, VPN, Hotspot and DMZ are defined by\n" +
			"the system; their networks can be changed, but they cannot be deleted.\n" +
			"`--networks` takes network names from `unifi networks get`.\n" +
			"\n" +
			"This kind is served by the official Network API.",
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
