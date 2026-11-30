// Package portforwards implements the `unifi port-forwards` subject: port forwarding rules.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package portforwards

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi port-forwards` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindPortForward)

	cmd := support.Structural(&cobra.Command{
		Use:     "port-forwards",
		Aliases: []string{"pf", "port-forward"},
		Short:   "Manage port forwarding rules",
		Long: "Manage port forwards: rules that hand connections arriving on a WAN port to\n" +
			"a device inside the network, as found under Settings > Routing.\n" +
			"\n" +
			"Ports are text, because the controller accepts ranges such as 8000-8010.\n" +
			"\n" +
			"This kind is served by the controller's internal API.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
