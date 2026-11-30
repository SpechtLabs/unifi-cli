// Package groups implements the `unifi firewall groups` subject: legacy firewall address and port groups.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package groups

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi firewall groups` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindFirewallGroup)

	cmd := support.Structural(&cobra.Command{
		Use:     "groups",
		Aliases: []string{"group"},
		Short:   "Manage legacy firewall address and port groups",
		Long: "Manage the address and port groups of the legacy firewall: named lists of\n" +
			"addresses, subnets or ports that legacy rules and port forwards refer to.\n" +
			"\n" +
			"This kind is served by the controller's internal API, whose shape can\n" +
			"change between UniFi Network versions.",
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
