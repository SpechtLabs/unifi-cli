// Package internet implements the `unifi internet` subject: internet (WAN) connections.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package internet

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi internet` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindInternet)

	cmd := support.Structural(&cobra.Command{
		Use:     "internet",
		Aliases: []string{"wan"},
		Short:   "Manage internet (WAN) connections",
		Long: "Manage the site's internet connections: the WAN uplinks with their\n" +
			"connection type, DNS servers and failover or load-balancing role, as found\n" +
			"under Settings > Internet.\n" +
			"\n" +
			"Changing a WAN connection can cut the site off from the internet, and with\n" +
			"it your own access to a remote controller. Use `set --dry-run` first.\n" +
			"\n" +
			"This kind is served by the controller's internal API.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
