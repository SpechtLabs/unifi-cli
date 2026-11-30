// Package dns implements the `unifi dns` subject: local DNS records and DNS policies.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package dns

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi dns` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindDNSPolicy)

	cmd := support.Structural(&cobra.Command{
		Use:     "dns",
		Aliases: []string{"dns-policies", "dns-records"},
		Short:   "Manage local DNS records and DNS policies",
		Long: "Manage local DNS records and DNS policies: host records the gateway answers\n" +
			"itself, aliases, and domains it forwards to another DNS server.\n" +
			"\n" +
			"An object is named by its domain. `--value` sets the field that fits the\n" +
			"record's type: the address of an A or AAAA record, the target of a CNAME,\n" +
			"the DNS server of a FORWARD_DOMAIN. Pass `--type` together with `--value`\n" +
			"when creating a record.\n" +
			"\n" +
			"This kind is served by the official Network API.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
