// Package contentfilters implements the `unifi content-filters` subject: content filters per network or client.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package contentfilters

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi content-filters` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindContentFilter)

	cmd := support.Structural(&cobra.Command{
		Use:     "content-filters",
		Aliases: []string{"content-filter", "content-filtering"},
		Short:   "Manage content filters",
		Long: "Manage content filters: block site categories, ads and single domains, and\n" +
			"enforce safe search, for selected networks or clients, optionally on a\n" +
			"schedule.\n\n" +
			"Categories, networks, clients, the allow and block lists and safe search\n" +
			"are lists; a list replaces the whole field.\n\n" +
			"This kind is served by the controller's internal v2 API, whose shape can\n" +
			"change between UniFi Network versions.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
