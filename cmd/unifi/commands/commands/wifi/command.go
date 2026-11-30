// Package wifi implements the `unifi wifi` subject: WiFi networks (SSIDs).
//
//	command.go  the subject and its verbs, built by resourcecmd
//	flags.go    the kind's typed flags and help examples
//	options.go  the collaborators shared by every verb
package wifi

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi wifi` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindWifiBroadcast)

	cmd := support.Structural(&cobra.Command{
		Use:     "wifi",
		Aliases: []string{"wlan", "ssids", "ssid"},
		Short:   "Manage WiFi networks (SSIDs)",
		Long: "Manage the site's WiFi broadcasts: the SSIDs your access points announce,\n" +
			"with their security mode, the network clients land on, and the radio bands,\n" +
			"as found under Settings > WiFi.\n" +
			"\n" +
			"`--network` takes the name of a network from `unifi networks get`. A\n" +
			"personal security mode needs a passphrase: pipe it in with\n" +
			"`--passphrase-stdin`, or run the command on a terminal to be asked for it.\n" +
			"It is never taken from a flag's value. `set --passphrase-stdin` rotates it.\n\n" +
			"This kind is served by the official Network API.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor, verbOptions()...)...)

	return cmd
}
