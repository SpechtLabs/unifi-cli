// Package acls implements the `unifi acls` subject: switch ACL rules.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package acls

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi acls` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindACLRule)

	cmd := support.Structural(&cobra.Command{
		Use:     "acls",
		Aliases: []string{"acl", "acl-rules"},
		Short:   "Manage switch ACL rules",
		Long: "Manage switch ACL rules: layer-2 and layer-3 filters enforced by the\n" +
			"switches themselves, so they also apply between devices in the same VLAN\n" +
			"where the gateway's firewall never sees the traffic.\n" +
			"\n" +
			"Source and destination filters are nested objects; write them with `edit`,\n" +
			"or in a manifest for `unifi apply`.\n" +
			"\n" +
			"This kind is served by the official Network API.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
