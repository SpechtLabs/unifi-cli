package devices

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	devicesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/devices"
)

// action describes one verb that acts on a device.
type action struct {
	verb    string
	short   string
	long    string
	example string
	action  api.DeviceAction
	confirm string
	done    string
	failed  string
	hint    string
	allowed func(device api.Device) humane.Error
}

// The device actions.
var (
	restartAction = action{
		verb: "restart", short: "Restart a device", action: api.DeviceActionRestart,
		long: "Restart a device. Everything connected through it loses its connection\n" +
			"until the device is back, which usually takes one to three minutes.",
		example: "  unifi devices restart \"AP Living Room\"\n  unifi devices restart \"Core Switch\" --yes",
		confirm: "Restart %s? Everything connected through it goes offline while it boots.",
		done:    "Restarting %s.", failed: "The device %q could not be restarted.",
		hint: "Watch it come back with `unifi devices get`.",
	}
	adoptAction = action{
		verb: "adopt", short: "Adopt a device that is waiting for adoption", action: api.DeviceActionAdopt,
		long: "Adopt a new device into the site. Devices waiting for adoption are\n" +
			"listed by `unifi devices get --pending`.",
		example: "  unifi devices get --pending\n  unifi devices adopt \"USW Flex Mini\"\n  unifi devices adopt 02:15:6d:00:01:20",
		done:    "Adopting %s.", failed: "The device %q could not be adopted.",
		hint:    "Adoption takes a minute or two; follow it with `unifi devices get`.",
		allowed: adoptable,
	}
	forgetAction = action{
		verb: "forget", short: "Remove a device from the site", action: api.DeviceActionForget,
		long: "Remove a device from the site. The device is reset to its factory\n" +
			"defaults and has to be adopted again before it can be used.",
		example: "  unifi devices forget \"AP Garden\"\n  unifi devices forget \"AP Garden\" --yes",
		confirm: "Forget %s? It is removed from the site and reset to factory defaults.",
		done:    "Forgot %s.", failed: "The device %q could not be forgotten.",
	}
)

// adoptable refuses to adopt a device that already belongs to the site.
func adoptable(device api.Device) humane.Error {
	if device.State == api.DevicePendingAdoption {
		return nil
	}

	return humane.New(fmt.Sprintf("The device %q is already adopted.", devicesview.DisplayName(device)),
		"List the devices waiting for adoption with `unifi devices get --pending`.")
}

// newActionCommand returns the command of one device action.
func newActionCommand(opts *options, verb action) *cobra.Command {
	cmd := &cobra.Command{
		Use:               verb.verb + " <device>",
		Short:             verb.short,
		Long:              verb.long,
		Example:           verb.example,
		Args:              support.ExactArgs("device"),
		ValidArgsFunction: completion.FirstArg(completion.Devices(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAction(cmd, opts, verb, args[0])
		},
	}

	if verb.confirm != "" {
		support.AddYesFlag(cmd)
	}

	return cmd
}

// runAction performs a device action after confirmation.
func runAction(cmd *cobra.Command, opts *options, verb action, reference string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	session, device, deviceErr := scope.Device(reference)
	if deviceErr != nil {
		return deviceErr
	}

	name := devicesview.DisplayName(device)

	if verb.allowed != nil {
		if allowedErr := verb.allowed(device); allowedErr != nil {
			return allowedErr
		}
	}

	if verb.confirm != "" {
		if confirmErr := scope.Confirm(fmt.Sprintf(verb.confirm, name)); confirmErr != nil {
			return confirmErr
		}
	}

	if actionErr := session.Client.DeviceAction(scope.Context(), session.Site, device, verb.action); actionErr != nil {
		return humane.Wrap(actionErr, fmt.Sprintf(verb.failed, name), writeAdvice)
	}

	message := fmt.Sprintf(verb.done, name)

	hints := []string{}
	if verb.hint != "" {
		hints = append(hints, verb.hint)
	}

	return scope.Success(support.Result{Status: "ok", Message: message}, message, hints...)
}

// writeAdvice is the advice for a change the controller refused.
const writeAdvice = "Check that your API key may change the network; read-only keys cannot."

// locateConfig holds the flags of `unifi devices locate`.
type locateConfig struct {
	off bool
}

// newLocateCommand returns `unifi devices locate`.
func newLocateCommand(opts *options) *cobra.Command {
	cfg := &locateConfig{}

	cmd := &cobra.Command{
		Use:   "locate <device>",
		Short: "Blink a device's LED to find it",
		Long: "Blink the LED of a device so that you can find it in a rack or on a\n" +
			"ceiling. The LED keeps blinking until you pass --off.",
		Example:           "  unifi devices locate \"Office Switch\"\n  unifi devices locate \"Office Switch\" --off",
		Args:              support.ExactArgs("device"),
		ValidArgsFunction: completion.FirstArg(completion.Devices(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLocate(cmd, opts, cfg, args[0])
		},
	}

	cmd.Flags().BoolVar(&cfg.off, "off", false, "stop blinking")

	return cmd
}

// runLocate starts or stops the locate LED of a device.
func runLocate(cmd *cobra.Command, opts *options, cfg *locateConfig, reference string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	session, device, deviceErr := scope.Device(reference)
	if deviceErr != nil {
		return deviceErr
	}

	name := devicesview.DisplayName(device)

	wanted, message, hints := api.DeviceActionLocate, fmt.Sprintf("The LED of %s is blinking.", name),
		[]string{fmt.Sprintf("Stop it with `unifi devices locate %q --off`.", name)}
	if cfg.off {
		wanted, message, hints = api.DeviceActionUnlocate, fmt.Sprintf("The LED of %s stopped blinking.", name), nil
	}

	if actionErr := session.Client.DeviceAction(scope.Context(), session.Site, device, wanted); actionErr != nil {
		return humane.Wrap(actionErr, fmt.Sprintf("The LED of device %q could not be changed.", name), writeAdvice)
	}

	return scope.Success(support.Result{Status: "ok", Message: message}, message, hints...)
}
