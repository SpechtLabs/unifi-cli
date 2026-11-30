// Package routes implements the `unifi traffic routes` subject: policy engine traffic routes.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package routes

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi traffic routes` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindTrafficRoute)

	cmd := support.Structural(&cobra.Command{
		Use:     "routes",
		Aliases: []string{"route"},
		Short:   "Manage traffic routes",
		Long: "Manage traffic routes: send traffic of selected devices, matched by domain,\n" +
			"IP address or region, through a specific WAN or VPN client tunnel.\n" +
			"\n" +
			"A route is named by its description. Targets and matched domains are\n" +
			"nested objects; write them with `edit`, or in a manifest for `unifi apply`.\n" +
			"\n" +
			"This kind is served by the controller's internal v2 API, whose shape can\n" +
			"change between UniFi Network versions.",
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
