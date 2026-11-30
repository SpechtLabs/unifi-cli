// Package firewall implements the `unifi firewall` subject: the zone-based firewall and its groups.
//
//	command.go  the structural parent of the child subjects
//	options.go  the collaborators shared by every child
package firewall

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/firewall/groups"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/firewall/policies"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/firewall/zones"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the `unifi firewall` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:     "firewall",
		Aliases: []string{"fw"},
		Short:   "Manage the zone-based firewall",
		Long: "Manage the zone-based firewall, as found under Settings > Policy Engine.\n" +
			"\n" +
			"Zones group networks; policies allow or block traffic from one zone to\n" +
			"another. Groups are the address and port groups of the legacy firewall,\n" +
			"which older rules and port forwards still refer to.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(
		zones.NewCommand(zones.WithApp(opts.application)),
		policies.NewCommand(policies.WithApp(opts.application)),
		groups.NewCommand(groups.WithApp(opts.application)),
	)

	return cmd
}
