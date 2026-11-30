// Package knownclients implements the `unifi known-clients` subject: client records: aliases, fixed IPs and notes.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package knownclients

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi known-clients` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindKnownClient)

	cmd := support.Structural(&cobra.Command{
		Use:     "known-clients",
		Aliases: []string{"known-client"},
		Short:   "Manage client records: aliases, fixed IPs and notes",
		Long: "Manage the controller's records of known clients, online or not: the alias\n" +
			"shown instead of the hostname, a fixed IP address handed out by DHCP, and a\n" +
			"note.\n" +
			"\n" +
			"A record is named by the client's MAC address. For the clients connected\n" +
			"right now, and for blocking or reconnecting them, use `unifi clients`.\n" +
			"\n" +
			"This kind is served by the controller's internal API.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
