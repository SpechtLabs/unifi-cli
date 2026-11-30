// Package policies implements the `unifi firewall policies` subject: zone-based firewall policies.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package policies

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi firewall policies` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindFirewallPolicy)

	cmd := support.Structural(&cobra.Command{
		Use:     "policies",
		Aliases: []string{"policy", "rules"},
		Short:   "Manage zone-based firewall policies",
		Long: "Manage firewall policies: each allows, blocks or rejects traffic from a\n" +
			"source zone to a destination zone, optionally narrowed by a traffic filter.\n" +
			"\n" +
			"`--source` and `--destination` take zone names from\n" +
			"`unifi firewall zones get`. Filters on addresses, ports and protocols are\n" +
			"nested objects; write them with `edit`, or in a manifest for `unifi apply`.\n" +
			"\n" +
			"This kind is served by the official Network API.",
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
