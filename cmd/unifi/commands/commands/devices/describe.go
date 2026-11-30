package devices

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	devicesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/devices"
)

// newDescribeCommand returns `unifi devices describe`.
func newDescribeCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "describe <device>",
		Short: "Show everything known about one device",
		Long: "Show a device's identity, firmware, load and uplink.\n\n" +
			"Switches and gateways add their faceplate and the power their ports\n" +
			"deliver; access points add their radios.",
		Example: "  unifi devices describe \"Core Switch\"\n" +
			"  unifi devices describe \"AP Living Room\"\n" +
			"  unifi devices describe 192.168.1.1 --output json",
		Args:              support.ExactArgs("device"),
		ValidArgsFunction: completion.FirstArg(completion.Devices(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			scope, scopeErr := support.Begin(cmd, opts.application)
			if scopeErr != nil {
				return scopeErr
			}

			_, device, deviceErr := scope.Device(args[0])
			if deviceErr != nil {
				return deviceErr
			}

			return scope.Emit(device, func() string {
				return devicesview.Describe(scope.Theme, device, scope.Width, devicesview.Options{Now: opts.application.Now()})
			})
		},
	}
}
