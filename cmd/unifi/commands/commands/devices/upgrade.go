package devices

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	devicesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/devices"
)

// verbUpgrade is the action name of a firmware update in results.
const verbUpgrade = "upgrade"

// upgradeConfig holds the flags of `unifi devices upgrade`.
type upgradeConfig struct {
	all bool
}

// newUpgradeCommand returns `unifi devices upgrade`.
func newUpgradeCommand(opts *options) *cobra.Command {
	cfg := &upgradeConfig{}

	upgradable := completion.DevicesWhere(opts.application, verbUpgrade, func(device api.Device) bool { return device.Upgradable })

	cmd := &cobra.Command{
		Use:   "upgrade [device]...",
		Short: "Update the firmware of devices, or of every device with --all",
		Long: "Install the firmware update that is available for the named devices.\n" +
			"A device restarts while it updates, so everything connected through it\n" +
			"goes offline for a few minutes; updating a device that is online asks\n" +
			"for confirmation.\n\n" +
			"With --all every device that has an update is updated; the devices are\n" +
			"listed before you confirm. See what is waiting with\n" +
			"`unifi devices get --upgradable`.\n\n" +
			"Several devices are updated from the edge of the network inwards:\n" +
			"access points and the switches furthest from the gateway first, the\n" +
			"gateway last, so that no device loses its uplink in the middle of its\n" +
			"own update. A device that fails does not stop the others; the command\n" +
			"reports every device and exits with an error if one failed.",
		Example: "  unifi devices get --upgradable\n" +
			"  unifi devices upgrade \"Office Switch\"\n" +
			"  unifi devices upgrade \"Office Switch\" \"AP Office\" --yes\n" +
			"  unifi devices upgrade --all\n" +
			"  unifi devices upgrade --all --yes",
		Args:              cobra.ArbitraryArgs,
		ValidArgsFunction: completion.Each(upgradable),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUpgrade(cmd, opts, cfg, args)
		},
	}

	cmd.Flags().BoolVar(&cfg.all, "all", false, "update every device that has an update available")
	support.AddYesFlag(cmd)

	return cmd
}

// upgradeStep is one device of an update run.
type upgradeStep struct {
	device    api.Device
	unchanged string

	// impossible says why the device cannot be updated.
	impossible humane.Error
}

// runUpgrade updates the named devices or, with --all, every upgradable one.
func runUpgrade(cmd *cobra.Command, opts *options, cfg *upgradeConfig, args []string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	switch {
	case cfg.all && len(args) > 0:
		return humane.New("`--all` and device names cannot be combined.",
			"Name the devices, or pass `--all` on its own to update every device.")
	case !cfg.all && len(args) == 0:
		return humane.New("No device was named.",
			"Name the devices to update, as in `unifi devices upgrade \"Office Switch\"`.",
			"Pass `--all` to update every device that has an update available.")
	}

	session, devices, devicesErr := scope.Devices()
	if devicesErr != nil {
		return devicesErr
	}

	steps, stepsErr := upgradeSteps(devices, cfg, args)
	if stepsErr != nil {
		return stepsErr
	}

	// One named device that cannot be updated is a failed command, with
	// its advice; among several it is one line of the report.
	if len(steps) == 1 && steps[0].impossible != nil {
		return steps[0].impossible
	}

	pending := pendingUpgrades(steps)

	if len(pending) == 0 && cfg.all {
		return scope.Emit([]support.ActionResult{}, func() string {
			return notice.Info(scope.Theme, "Every device runs its latest firmware.").Render(scope.Width)
		})
	}

	if confirmErr := confirmUpgrade(scope, pending, cfg.all); confirmErr != nil {
		return confirmErr
	}

	results := make([]support.ActionResult, 0, len(steps))
	outcomes := make([]devicesview.UpgradeOutcome, 0, len(steps))

	for _, step := range steps {
		result, outcome, upgradeErr := step.run(scope, func(device api.Device) humane.Error {
			return session.Client.DeviceAction(scope.Context(), session.Site, device, api.DeviceActionUpgrade)
		})

		// One named device that fails is an ordinary error, with its cause.
		if upgradeErr != nil && len(steps) == 1 && !cfg.all {
			return upgradeErr
		}

		results = append(results, result)
		outcomes = append(outcomes, outcome)
	}

	return reportUpgrade(scope, results, outcomes, cfg.all)
}

// upgradeSteps picks the devices of the run and orders them leaf-first.
func upgradeSteps(devices []api.Device, cfg *upgradeConfig, args []string) ([]upgradeStep, humane.Error) {
	targets := []api.Device{}

	if cfg.all {
		// --all takes what can be updated right now; a device that is
		// offline gets its update when it is back.
		for _, device := range devices {
			if device.Upgradable && device.State == api.DeviceOnline {
				targets = append(targets, device)
			}
		}
	}

	seen := map[string]bool{}

	for _, reference := range args {
		device, findErr := query.FindDevice(devices, reference)
		if findErr != nil {
			return nil, findErr
		}

		if !seen[device.MAC] {
			seen[device.MAC] = true

			targets = append(targets, device)
		}
	}

	query.SortLeafFirst(targets, devices)

	steps := make([]upgradeStep, 0, len(targets))

	for _, device := range targets {
		name := devicesview.DisplayName(device)
		step := upgradeStep{device: device}

		switch {
		case !device.Upgradable:
			step.unchanged = fmt.Sprintf("%s already runs its latest firmware (%s).", name, device.Version)
		case device.State != api.DeviceOnline:
			step.impossible = humane.New(fmt.Sprintf("The device %q is not online, so its firmware cannot be updated.", name),
				"Bring it back first; `unifi devices describe "+fmt.Sprintf("%q", name)+"` shows its state and its uplink.",
				"Leave it out, or use `--all`, which only takes devices that can be updated right now.")
		}

		steps = append(steps, step)
	}

	return steps, nil
}

// pendingUpgrades lists the devices that will actually be updated.
func pendingUpgrades(steps []upgradeStep) []api.Device {
	pending := make([]api.Device, 0, len(steps))

	for _, step := range steps {
		if step.unchanged == "" && step.impossible == nil {
			pending = append(pending, step.device)
		}
	}

	return pending
}

// confirmUpgrade asks before devices that are online restart. Someone who
// is about to be asked has to see what the question is about, so the list of
// updates goes to the diagnostics stream first; with --yes nobody is asked
// and the list is part of the result instead.
func confirmUpgrade(scope *support.Scope, pending []api.Device, all bool) humane.Error {
	if len(pending) == 0 {
		return nil
	}

	question := fmt.Sprintf("Update the firmware of %s? Each restarts while it updates.", countDevices(len(pending)))

	if len(pending) == 1 {
		device := pending[0]
		question = fmt.Sprintf("Update %s from %s to %s? It restarts while it updates.",
			devicesview.DisplayName(device), device.Version, upgradeTarget(device))
	}

	if confirmed, _ := scope.Cmd.Flags().GetBool(support.FlagYes); !confirmed && (all || len(pending) > 1) {
		scope.Note(devicesview.Upgrades(scope.Theme, pending, scope.Width))
	}

	return scope.Confirm(question)
}

// upgradeTarget names the firmware an update installs.
func upgradeTarget(device api.Device) string {
	if device.UpgradeVersion == "" {
		return "the latest firmware"
	}

	return device.UpgradeVersion
}

// run updates one device and reports what happened, for machines and for
// the result table.
func (step upgradeStep) run(scope *support.Scope, upgrade func(device api.Device) humane.Error) (support.ActionResult, devicesview.UpgradeOutcome, humane.Error) {
	device := step.device
	name := devicesview.DisplayName(device)
	target := deviceTarget(device)

	if step.impossible != nil {
		return support.Failed(verbUpgrade, target, step.impossible.Error()),
			devicesview.UpgradeOutcome{Device: device, Result: "failed", Tone: theme.ToneDanger, Detail: "not online"}, step.impossible
	}

	if step.unchanged != "" {
		return support.Unchanged(verbUpgrade, target, step.unchanged),
			devicesview.UpgradeOutcome{Device: device, Result: "up to date", Tone: theme.ToneMuted}, nil
	}

	if upgradeErr := upgrade(device); upgradeErr != nil {
		scope.App.Logger().Error("firmware update failed", "device", name, "error", upgradeErr.Error())

		message := fmt.Sprintf("The firmware of %s could not be updated.", name)
		failed := support.FailedBecause(verbUpgrade, target, message, upgradeErr)

		return failed,
			devicesview.UpgradeOutcome{Device: device, Result: "failed", Tone: theme.ToneDanger, Detail: strings.TrimPrefix(failed.Message, message+" ")},
			humane.Wrap(upgradeErr, message, support.WriteAdvice(upgradeErr)...)
	}

	return support.Changed(verbUpgrade, target, fmt.Sprintf("Updating %s from %s to %s.", name, device.Version, upgradeTarget(device))),
		devicesview.UpgradeOutcome{Device: device, Result: "started", Tone: theme.ToneSuccess}, nil
}

// reportUpgrade prints the outcome of the run: for one named device a
// notice, for several and for --all a table of every device followed by the
// tally. A failed device
// makes the command exit with an error after everything was reported.
func reportUpgrade(scope *support.Scope, results []support.ActionResult, outcomes []devicesview.UpgradeOutcome, all bool) error {
	if len(results) == 1 && !all {
		hints := []string{}
		if results[0].Status == support.StatusOK {
			hints = append(hints, "Follow the progress with `unifi devices get`.")
		}

		if emitErr := scope.ActedOnAll(results, hints...); emitErr != nil {
			return emitErr
		}

		return nil
	}

	started, failed := 0, 0

	for _, result := range results {
		switch result.Status {
		case support.StatusOK:
			started++
		case support.StatusFailed:
			failed++
		}
	}

	emitErr := scope.Emit(results, func() string {
		summary := notice.Success(scope.Theme, fmt.Sprintf("Started the firmware update of %s.", countDevices(started)),
			"Follow the progress with `unifi devices get`.")

		switch {
		case failed > 0:
			summary = notice.Error(scope.Theme,
				fmt.Sprintf("The firmware update failed for %s and was started for %d.", countDevices(failed), started),
				[]string{"Run the command again for the failed devices once the cause in the table is resolved."}, nil)
		case started == 0:
			summary = notice.Info(scope.Theme, "Every named device already runs its latest firmware.")
		}

		return layout.Rows(1, devicesview.UpgradeResults(scope.Theme, outcomes, scope.Width), summary.Render(scope.Width))
	})
	if emitErr != nil {
		return emitErr
	}

	if failed > 0 {
		return support.ExitCodeError{Code: support.ExitError}
	}

	return nil
}
