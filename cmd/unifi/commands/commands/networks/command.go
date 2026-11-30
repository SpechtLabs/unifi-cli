// Package networks implements the `unifi networks` subject: networks and VLANs.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package networks

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi networks` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindNetwork)

	cmd := support.Structural(&cobra.Command{
		Use:     "networks",
		Aliases: []string{"network", "vlans", "vlan"},
		Short:   "Manage networks and VLANs",
		Long: "Manage the site's networks: the LANs and VLANs with their subnet, DHCP\n" +
			"server and isolation settings, as found under Settings > Networks.\n" +
			"\n" +
			"A network is the layer-3 side of a VLAN. WiFi broadcasts (`unifi wifi`),\n" +
			"switch port profiles (`unifi port-profiles`) and firewall zones\n" +
			"(`unifi firewall zones`) refer to networks, so create the network first.\n" +
			"\n" +
			"This kind is served by the official Network API.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
