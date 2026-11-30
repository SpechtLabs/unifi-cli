// Package ddns implements the `unifi ddns` subject: dynamic DNS entries.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package ddns

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi ddns` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindDynamicDNS)

	cmd := support.Structural(&cobra.Command{
		Use:     "ddns",
		Aliases: []string{"dynamic-dns"},
		Short:   "Manage dynamic DNS entries",
		Long: "Manage dynamic DNS: the hostnames the gateway keeps pointed at its changing\n" +
			"WAN address through a DDNS provider, as found under Settings > Internet.\n" +
			"\n" +
			"An entry is named by its hostname. The provider's password is never passed\n" +
			"as a flag; set it with `edit`, or from a manifest with `unifi apply`.\n" +
			"\n" +
			"This kind is served by the controller's internal API.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
