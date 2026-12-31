// Package traffic implements the `unifi traffic` subject: traffic rules, traffic routes, QoS rules and traffic matching lists.
//
//	command.go  the structural parent of the child subjects
//	options.go  the collaborators shared by every child
package traffic

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/traffic/lists"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/traffic/qos"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/traffic/routes"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/traffic/rules"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the `unifi traffic` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:   "traffic",
		Short: "Manage traffic rules, traffic routes, QoS rules and matching lists",
		Long: "Manage the traffic side of the policy engine: rules that block, allow or\n" +
			"throttle traffic by app, domain or region; routes that steer selected\n" +
			"traffic through a specific WAN or VPN; QoS rules that prioritize or limit\n" +
			"it; and the port and address lists firewall policies match on.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(
		rules.NewCommand(rules.WithApp(opts.application)),
		routes.NewCommand(routes.WithApp(opts.application)),
		qos.NewCommand(qos.WithApp(opts.application)),
		lists.NewCommand(lists.WithApp(opts.application)),
	)

	return cmd
}
