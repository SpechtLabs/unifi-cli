// Package rules implements the `unifi traffic rules` subject: policy engine traffic rules.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package rules

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi traffic rules` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindTrafficRule)

	cmd := support.Structural(&cobra.Command{
		Use:     "rules",
		Aliases: []string{"rule"},
		Short:   "Manage traffic rules",
		Long: "Manage traffic rules: block, allow or rate-limit traffic for selected\n" +
			"devices or networks by app, app category, domain, IP address or region,\n" +
			"optionally on a schedule.\n" +
			"\n" +
			"A rule is named by its description. Targets and schedules are nested\n" +
			"objects; write them with `edit`, or in a manifest for `unifi apply`.\n" +
			"\n" +
			"This kind is served by the controller's internal v2 API, whose shape can\n" +
			"change between UniFi Network versions.",
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
