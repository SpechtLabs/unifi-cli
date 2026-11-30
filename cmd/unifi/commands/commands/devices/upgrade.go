package devices

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	devicesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/devices"
)

// upgradeConfig holds the flags of `unifi devices upgrade`.
type upgradeConfig struct {
	all bool
}

// Upgrade is the structured form of one started firmware update.
type Upgrade struct {
	// Device is the device's name.
	Device string `json:"device" yaml:"device"`

	// MAC is the device's MAC address.
	MAC string `json:"mac" yaml:"mac"`

	// From is the firmware version the device ran.
	From string `json:"from" yaml:"from"`

	// To is the firmware version the update installs.
	To string `json:"to,omitempty" yaml:"to,omitempty"`
}

// newUpgradeCommand returns `unifi devices upgrade`.
func newUpgradeCommand(opts *options) *cobra.Command {
	cfg := &upgradeConfig{}

	cmd := &cobra.Command{
		Use:   "upgrade [device]",
		Short: "Update a device's firmware, or every device's with --all",
		Long: "Install the firmware update that is available for a device. The device\n" +
			"restarts while it updates, so everything connected through it goes\n" +
			"offline for a few minutes.\n\n" +
			"With --all every device that has an update is updated; the devices are\n" +
			"listed before you confirm. See what is waiting with\n" +
			"`unifi devices get --upgradable`.",
		Example: "  unifi devices get --upgradable\n" +
			"  unifi devices upgrade \"Office Switch\"\n" +
			"  unifi devices upgrade --all\n" +
			"  unifi devices upgrade --all --yes",
		Args:              support.RangeArgs(0, "device"),
		ValidArgsFunction: completion.FirstArg(completion.Devices(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUpgrade(cmd, opts, cfg, args)
		},
	}

	cmd.Flags().BoolVar(&cfg.all, "all", false, "update every device that has an update available")
	support.AddYesFlag(cmd)

	return cmd
}

// runUpgrade updates one device or, with --all, every upgradable one.
func runUpgrade(cmd *cobra.Command, opts *options, cfg *upgradeConfig, args []string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	switch {
	case cfg.all && len(args) > 0:
		return humane.New("`--all` and a device name cannot be combined.",
			"Name one device, or pass `--all` on its own to update every device.")
	case !cfg.all && len(args) == 0:
		return humane.New("No device was named.",
			"Name the device to update, as in `unifi devices upgrade \"Office Switch\"`.",
			"Pass `--all` to update every device that has an update available.")
	}

	session, devices, devicesErr := scope.Devices()
	if devicesErr != nil {
		return devicesErr
	}

	targets, question, targetErr := upgradeTargets(devices, cfg, args)
	if targetErr != nil {
		return targetErr
	}

	if len(targets) == 0 {
		return scope.Emit([]Upgrade{}, func() string {
			return notice.Info(scope.Theme, "Every device runs its latest firmware.").Render(scope.Width)
		})
	}

	// Someone who is about to be asked has to see what the question is
	// about. With --yes nobody is asked, and the table is part of the result
	// instead: first what was updated, then that it was.
	confirmed, _ := cmd.Flags().GetBool(support.FlagYes)
	if cfg.all && !confirmed {
		scope.Note(devicesview.Upgrades(scope.Theme, targets, scope.Width))
	}

	if confirmErr := scope.Confirm(question); confirmErr != nil {
		return confirmErr
	}

	started := make([]Upgrade, 0, len(targets))

	for _, device := range targets {
		if actionErr := session.Client.DeviceAction(scope.Context(), session.Site, device, api.DeviceActionUpgrade); actionErr != nil {
			return humane.Wrap(actionErr, fmt.Sprintf("The firmware of device %q could not be updated.", devicesview.DisplayName(device)),
				append(startedAdvice(started), writeAdvice)...)
		}

		started = append(started, Upgrade{
			Device: devicesview.DisplayName(device), MAC: device.MAC, From: device.Version, To: device.UpgradeVersion,
		})
	}

	return scope.Emit(started, func() string {
		result := notice.Success(scope.Theme, upgradeMessage(started, cfg.all), "Follow the progress with `unifi devices get`.").Render(scope.Width)
		if !cfg.all {
			return result
		}

		return layout.Rows(1, devicesview.Upgrades(scope.Theme, targets, scope.Width), result)
	})
}

// upgradeTargets picks the devices to update and words the confirmation.
func upgradeTargets(devices []api.Device, cfg *upgradeConfig, args []string) ([]api.Device, string, humane.Error) {
	if cfg.all {
		targets := make([]api.Device, 0, len(devices))

		for _, device := range devices {
			if device.Upgradable {
				targets = append(targets, device)
			}
		}

		if sortErr := query.SortDevices(targets, "", false); sortErr != nil {
			return nil, "", sortErr
		}

		return targets, fmt.Sprintf("Update the firmware of %s? Each restarts while it updates.", plural(len(targets))), nil
	}

	device, findErr := query.FindDevice(devices, args[0])
	if findErr != nil {
		return nil, "", findErr
	}

	name := devicesview.DisplayName(device)

	if !device.Upgradable {
		return nil, "", humane.New(fmt.Sprintf("The device %q already runs its latest firmware (%s).", name, device.Version),
			"List the devices that have an update with `unifi devices get --upgradable`.")
	}

	question := fmt.Sprintf("Update %s from %s to %s? It restarts while it updates.", name, device.Version, device.UpgradeVersion)
	if device.UpgradeVersion == "" {
		question = fmt.Sprintf("Update the firmware of %s? It restarts while it updates.", name)
	}

	return []api.Device{device}, question, nil
}

// upgradeMessage words the success notice.
func upgradeMessage(started []Upgrade, all bool) string {
	// With --all the table above the notice already names every device
	// and its versions.
	if all || len(started) != 1 {
		return fmt.Sprintf("Started the firmware update of %s.", plural(len(started)))
	}

	if started[0].To == "" {
		return fmt.Sprintf("Updating %s.", started[0].Device)
	}

	return fmt.Sprintf("Updating %s from %s to %s.", started[0].Device, started[0].From, started[0].To)
}

// startedAdvice tells which updates were already started when one failed.
func startedAdvice(started []Upgrade) []string {
	if len(started) == 0 {
		return nil
	}

	return []string{fmt.Sprintf("The update of %s was already started; run the command again for the rest.", plural(len(started)))}
}

// plural counts devices in words, as in "1 device" or "3 devices".
func plural(count int) string {
	if count == 1 {
		return "1 device"
	}

	return fmt.Sprintf("%d devices", count)
}
