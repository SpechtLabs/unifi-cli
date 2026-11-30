// Package settings implements the `unifi settings` subject: the controller
// and site settings, which the controller keeps as one object per key.
//
//	command.go       the subject, its verbs and its shortcuts
//	options.go       the collaborators shared by every verb
//	descriptions.go  what the well-known setting keys are about
//	shortcuts.go     the named areas: updates, cybersecure, ha, management
package settings

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// NewCommand returns the `unifi settings` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindSetting)

	cmd := support.Structural(&cobra.Command{
		Use:     "settings",
		Aliases: []string{"setting"},
		Short:   "Manage controller and site settings",
		Long: "Manage the settings of the controller and the site: device management and\n" +
			"SSH, updates, backups, CyberSecure (intrusion detection and prevention),\n" +
			"high availability, the guest portal, NTP, country and more.\n\n" +
			"The controller keeps settings as one object per key, each with its own\n" +
			"fields. `get` lists the keys, `describe <key>` shows a key's fields,\n" +
			"`set <key> --set <field>=<value>` changes them and `edit <key>` opens them\n" +
			"in your editor. Settings always exist, so there is no create or delete.\n\n" +
			"The areas people look for by name have shortcuts with typed flags:\n" +
			"`updates`, `cybersecure`, `ha` and `management`.\n\n" +
			"Settings are served by the controller's internal API, whose shape can\n" +
			"change between UniFi Network versions.",
		GroupID: support.GroupSettings,
	})

	cmd.AddCommand(resourcecmd.Verbs(opts.application, descriptor,
		resourcecmd.WithNameHeader("Key"),
		resourcecmd.WithDescriptions(descriptions()),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: keyManagement, Set: "--set led_enabled=false", Filter: "enabled=true"}),
	)...)

	for _, shortcut := range shortcuts() {
		cmd.AddCommand(resourcecmd.NewShortcut(opts.application, descriptor, shortcut))
	}

	return cmd
}
