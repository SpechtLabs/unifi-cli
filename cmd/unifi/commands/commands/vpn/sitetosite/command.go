// Package sitetosite implements the `unifi vpn site-to-site` subject: site-to-site VPN tunnels.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package sitetosite

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi vpn site-to-site` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindSiteToSiteVPN)

	cmd := support.Structural(&cobra.Command{
		Use:     "site-to-site",
		Aliases: []string{"s2s", "site-vpn"},
		Short:   "Manage site-to-site VPN tunnels",
		Long: "Manage site-to-site VPN tunnels: IPsec or OpenVPN tunnels that join this\n" +
			"site's networks with those of another site.\n" +
			"\n" +
			"Pre-shared keys are never passed as flags; set them with `edit`, or from a\n" +
			"manifest with `unifi apply`.\n" +
			"\n" +
			"This kind is served by the controller's internal API.",
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
