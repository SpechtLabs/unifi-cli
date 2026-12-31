package devices

import (
	"slices"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// newConfigureCommands returns `unifi devices set` and `unifi devices edit`,
// which change a device's configuration. The other standard verbs are left
// out: this subject lists and describes devices with their live state.
func newConfigureCommands(opts *options) []*cobra.Command {
	descriptor := resourcecmd.Descriptor(opts.application, resource.KindDevice)

	verbs := resourcecmd.Verbs(opts.application, descriptor,
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Core Switch", Set: "--set led_override=off"}))

	verbs = slices.DeleteFunc(verbs, func(verb *cobra.Command) bool {
		return verb.Name() != "set" && verb.Name() != "edit"
	})

	for _, verb := range verbs {
		verb.Long += "\n\n" +
			"These are the fields `unifi export devices` writes: the name, IP settings,\n" +
			"ports, radios, LEDs and cellular backup. Ports are addressed by number, as\n" +
			"in `port_overrides.12.name`. Wrong IP settings can cut a device off from\n" +
			"the controller."
	}

	return verbs
}
