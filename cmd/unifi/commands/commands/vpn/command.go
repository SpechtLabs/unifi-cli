// Package vpn implements the `unifi vpn` subject: VPN servers, VPN clients and site-to-site VPNs.
//
//	command.go  the structural parent of the child subjects
//	options.go  the collaborators shared by every child
package vpn

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/vpn/clients"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/vpn/servers"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/vpn/sitetosite"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the `unifi vpn` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:   "vpn",
		Short: "Manage VPN servers, clients and site-to-site tunnels",
		Long: "Manage the site's VPNs, as found under Settings > VPN: servers that remote\n" +
			"users dial into, client tunnels the gateway dials out with, and\n" +
			"site-to-site tunnels that join two sites.\n" +
			"\n" +
			"These kinds are served by the controller's internal API, whose shape can\n" +
			"change between UniFi Network versions.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(
		servers.NewCommand(servers.WithApp(opts.application)),
		clients.NewCommand(clients.WithApp(opts.application)),
		sitetosite.NewCommand(sitetosite.WithApp(opts.application)),
	)

	return cmd
}
