// Package qos implements the `unifi traffic qos` subject: policy engine QoS rules.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package qos

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi traffic qos` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindQoSRule)

	cmd := support.Structural(&cobra.Command{
		Use:     "qos",
		Aliases: []string{"qos-rule"},
		Short:   "Manage QoS rules",
		Long: "Manage QoS rules: prioritize or limit traffic by source and destination,\n" +
			"such as an app category, optionally on a schedule.\n\n" +
			"Source, destination and schedule are nested objects; write them with\n" +
			"`edit`, or in a manifest for `unifi apply`.\n\n" +
			"This kind is served by the controller's internal v2 API, whose shape can\n" +
			"change between UniFi Network versions.",
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
