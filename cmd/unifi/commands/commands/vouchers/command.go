// Package vouchers implements the `unifi vouchers` subject: hotspot vouchers.
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package vouchers

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi vouchers` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindVoucher)

	cmd := support.Structural(&cobra.Command{
		Use:     "vouchers",
		Aliases: []string{"voucher"},
		Short:   "Manage hotspot vouchers",
		Long: "Manage hotspot vouchers: the codes guests enter in the captive portal to\n" +
			"get online for a limited time.\n" +
			"\n" +
			"The controller generates the code when a voucher is created; `get` shows\n" +
			"it. Vouchers cannot be changed after creation by the controller, so `set`\n" +
			"and `edit` are of little use here: delete the voucher and create a new one.\n" +
			"\n" +
			"This kind is served by the official Network API.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
