// Package lists implements the `unifi traffic lists` subject: traffic matching lists.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package lists

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi traffic lists` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindTrafficMatchingList)

	cmd := support.Structural(&cobra.Command{
		Use:     "lists",
		Aliases: []string{"list", "matching-lists"},
		Short:   "Manage port and IP address matching lists",
		Long: "Manage traffic matching lists: named lists of ports or IP addresses that\n" +
			"firewall policies refer to, so a set of values is maintained in one place.\n" +
			"\n" +
			"Items are objects such as {type: PORT_NUMBER, value: 443}; replace the\n" +
			"whole list with `--set 'items=[{type: PORT_NUMBER, value: 443}]'`, or write\n" +
			"it with `edit`.\n" +
			"\n" +
			"This kind is served by the official Network API.",
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
