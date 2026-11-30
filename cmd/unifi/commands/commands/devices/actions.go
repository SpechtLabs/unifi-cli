package devices

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	devicesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/devices"
)

// action describes one verb that acts on devices.
type action struct {
	verb    string
	short   string
	long    string
	example string
	action  api.DeviceAction

	// several reports whether the verb takes more than one device.
	several bool

	// check looks at a device's state before anything is done. It returns
	// an error when the action is impossible, or a message when there is
	// nothing to do because the device already is where the action leads.
	check func(device api.Device) (unchanged string, impossible humane.Error)

	// disrupts reports whether the action takes something offline that
	// is live right now, or destroys something; only then it asks first.
	disrupts func(device api.Device) bool

	// question asks for confirmation; it takes the names of the devices.
	question string

	// done, failed and hint word the outcome; done and failed take the
	// name of the device.
	done   string
	failed string
	hint   string

	// offers picks the devices shell completion offers for the verb.
	offers func(device api.Device) bool
}

// The device actions.
var (
	restartAction = action{
		verb: "restart", short: "Restart one or more devices", action: api.DeviceActionRestart, several: true,
		long: "Restart devices. Everything connected through a device loses its\n" +
			"connection until the device is back, which usually takes one to three\n" +
			"minutes, so restarting a device that is online asks for confirmation.\n" +
			"A device that is offline cannot be restarted from here.",
		example: "  unifi devices restart \"AP Living Room\"\n" +
			"  unifi devices restart \"AP Living Room\" \"AP Office\" --yes",
		check:    reachable("restarted"),
		disrupts: isOnline,
		question: "Restart %s? Everything connected through it goes offline while it boots.",
		done:     "Restarting %s.", failed: "The device %q could not be restarted.",
		hint:   "Watch it come back with `unifi devices get`.",
		offers: isOnline,
	}
	adoptAction = action{
		verb: "adopt", short: "Adopt a device that is waiting for adoption", action: api.DeviceActionAdopt,
		long: "Adopt a new device into the site. Devices waiting for adoption are\n" +
			"listed by `unifi devices get --pending`.",
		example: "  unifi devices get --pending\n  unifi devices adopt \"USW Flex Mini\"\n  unifi devices adopt 02:15:6d:00:01:20",
		check:   adoptable,
		done:    "Adopting %s.", failed: "The device %q could not be adopted.",
		hint:   "Adoption takes a minute or two; follow it with `unifi devices get`.",
		offers: func(device api.Device) bool { return device.State == api.DevicePendingAdoption },
	}
	forgetAction = action{
		verb: "forget", short: "Remove a device from the site", action: api.DeviceActionForget,
		long: "Remove a device from the site. The device is reset to its factory\n" +
			"defaults and has to be adopted again before it can be used, so the\n" +
			"command always asks for confirmation.",
		example:  "  unifi devices forget \"AP Garden\"\n  unifi devices forget \"AP Garden\" --yes",
		disrupts: func(api.Device) bool { return true },
		question: "Forget %s? It is removed from the site and reset to factory defaults.",
		done:     "Forgot %s.", failed: "The device %q could not be forgotten.",
		offers: func(device api.Device) bool { return device.State != api.DevicePendingAdoption },
	}
	locateAction = action{
		verb: "locate", short: "Blink the LED of devices to find them", action: api.DeviceActionLocate, several: true,
		check: reachable("located"),
		done:  "The LED of %s is blinking.", failed: "The LED of device %q could not be changed.",
		offers: isOnline,
	}
	unlocateAction = action{
		verb: "locate", action: api.DeviceActionUnlocate, several: true,
		check: reachable("located"),
		done:  "The LED of %s stopped blinking.", failed: "The LED of device %q could not be changed.",
	}
)

// isOnline reports whether a device is up and reachable.
func isOnline(device api.Device) bool {
	return device.State == api.DeviceOnline
}

// reachable returns the check of an action the controller can only ask of a
// device it can reach. done is the past participle for the message, as in
// "restarted".
func reachable(done string) func(device api.Device) (string, humane.Error) {
	return func(device api.Device) (string, humane.Error) {
		name := devicesview.DisplayName(device)

		switch device.State {
		case api.DeviceOnline, api.DeviceUpdating, api.DeviceAdopting, api.DeviceUnknown:
			return "", nil
		case api.DevicePendingAdoption:
			return "", humane.New(fmt.Sprintf("The device %q is not adopted yet, so it cannot be %s.", name, done),
				fmt.Sprintf("Adopt it first with `unifi devices adopt %q`.", name))
		case api.DeviceOffline:
		}

		return "", humane.New(fmt.Sprintf("The device %q is offline, so it cannot be %s.", name, done),
			"The controller cannot reach it. Check its power and its uplink; `unifi devices describe "+fmt.Sprintf("%q", name)+"` shows what it hangs on.",
			"If its switch port powers it, `unifi ports cycle <switch> <port>` restarts it.")
	}
}

// adoptable finds that there is nothing to adopt about a device that
// already belongs to the site.
func adoptable(device api.Device) (string, humane.Error) {
	if device.State == api.DevicePendingAdoption {
		return "", nil
	}

	return fmt.Sprintf("%s is already adopted.", devicesview.DisplayName(device)), nil
}

// newActionCommand returns the command of one device action.
func newActionCommand(opts *options, verb action) *cobra.Command {
	cmd := &cobra.Command{
		Use:     verb.verb + " <device>",
		Short:   verb.short,
		Long:    verb.long,
		Example: verb.example,
		Args:    support.ExactArgs("device"),
		ValidArgsFunction: completion.FirstArg(
			completion.DevicesWhere(opts.application, verb.verb, verb.offers)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAction(cmd, opts, verb, args)
		},
	}

	if verb.several {
		cmd.Use = verb.verb + " <device>..."
		cmd.Args = atLeastOne
		cmd.ValidArgsFunction = completion.Each(completion.DevicesWhere(opts.application, verb.verb, verb.offers))
	}

	support.AddYesFlag(cmd)

	return cmd
}

// atLeastOne validates the arguments of a verb that takes several devices.
func atLeastOne(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return nil
	}

	return humane.New(fmt.Sprintf("`%s` needs at least one device.", cmd.CommandPath()),
		fmt.Sprintf("Name the devices, as in `%s \"AP Living Room\" \"AP Office\"`.", cmd.CommandPath()),
		"List them with `unifi devices get`.")
}

// newLocateCommand returns `unifi devices locate`.
func newLocateCommand(opts *options) *cobra.Command {
	off := false

	cmd := newActionCommand(opts, locateAction)
	cmd.Long = "Blink the LED of devices so that you can find them in a rack or on a\n" +
		"ceiling. The LED keeps blinking until you pass --off."
	cmd.Example = "  unifi devices locate \"Office Switch\"\n" +
		"  unifi devices locate \"Office Switch\" \"Core Switch\"\n" +
		"  unifi devices locate \"Office Switch\" --off"
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		verb := locateAction
		if off {
			verb = unlocateAction
		} else if len(args) == 1 {
			verb.hint = fmt.Sprintf("Stop it with `unifi devices locate %q --off`.", args[0])
		}

		return runAction(cmd, opts, verb, args)
	}

	cmd.Flags().BoolVar(&off, "off", false, "stop blinking")

	return cmd
}

// planned is one device an action is about to act on, with what the check
// of its state found.
type planned struct {
	device    api.Device
	unchanged string

	// impossible says why the action cannot be carried out on this target.
	impossible humane.Error
}

// runAction performs a device action on the named devices: it checks every
// device first, asks once when something live is about to go offline, and
// then acts on each device, going on past a device that fails.
func runAction(cmd *cobra.Command, opts *options, verb action, references []string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	session, devices, devicesErr := scope.Devices()
	if devicesErr != nil {
		return devicesErr
	}

	plan, planErr := verb.plan(devices, references)
	if planErr != nil {
		return planErr
	}

	// One target that cannot be acted on is a failed command, with its
	// advice; among several it is one line of the report.
	if len(plan) == 1 && plan[0].impossible != nil {
		return plan[0].impossible
	}

	if confirmErr := verb.confirm(scope, plan); confirmErr != nil {
		return confirmErr
	}

	results := make([]support.ActionResult, 0, len(plan))

	for _, item := range plan {
		result, actionErr := verb.perform(scope, session, item)

		// One target that failed is a failed command, reported like any
		// other error, with its cause; among several, a failure is one
		// line of the report.
		if actionErr != nil && len(plan) == 1 {
			return actionErr
		}

		results = append(results, result)
	}

	hints := []string{}
	if verb.hint != "" {
		hints = append(hints, verb.hint)
	}

	if !verb.several {
		return scope.Acted(results[0], hints...)
	}

	if emitErr := scope.ActedOnAll(results, hints...); emitErr != nil {
		return emitErr
	}

	if support.AnyFailed(results) {
		return support.ExitCodeError{Code: support.ExitError}
	}

	return nil
}

// plan resolves the references and checks the state of every device. A name
// that matches nothing, or several things, makes the whole request
// meaningless and fails it before anything is done. A device that is named
// well but cannot be acted on is a result of its own: the others are still
// acted on.
func (verb action) plan(devices []api.Device, references []string) ([]planned, humane.Error) {
	plan := make([]planned, 0, len(references))
	seen := map[string]bool{}

	for _, reference := range references {
		device, findErr := query.FindDevice(devices, reference)
		if findErr != nil {
			return nil, findErr
		}

		if seen[device.MAC] {
			continue
		}

		seen[device.MAC] = true
		item := planned{device: device}

		if verb.check != nil {
			item.unchanged, item.impossible = verb.check(device)
		}

		plan = append(plan, item)
	}

	return plan, nil
}

// confirm asks once for all devices the action takes offline or destroys.
func (verb action) confirm(scope *support.Scope, plan []planned) humane.Error {
	names := []string{}

	for _, item := range plan {
		if item.unchanged == "" && item.impossible == nil && verb.disrupts != nil && verb.disrupts(item.device) {
			names = append(names, devicesview.DisplayName(item.device))
		}
	}

	if len(names) == 0 {
		return nil
	}

	return scope.Confirm(fmt.Sprintf(verb.question, format.List(names)))
}

// perform acts on one device and reports the outcome: as a result for the
// report of several devices, and, when it failed, as the error with its
// cause and advice.
func (verb action) perform(scope *support.Scope, session app.Session, item planned) (support.ActionResult, humane.Error) {
	name := devicesview.DisplayName(item.device)
	target := deviceTarget(item.device)

	if item.impossible != nil {
		return support.Failed(verb.verb, target, item.impossible.Error()), item.impossible
	}

	if item.unchanged != "" {
		return support.Unchanged(verb.verb, target, item.unchanged), nil
	}

	if actionErr := session.Client.DeviceAction(scope.Context(), session.Site, item.device, verb.action); actionErr != nil {
		scope.App.Logger().Error("device action failed", "action", verb.verb, "device", name, "error", actionErr.Error())

		message := fmt.Sprintf(verb.failed, name)

		return support.FailedBecause(verb.verb, target, message, actionErr), humane.Wrap(actionErr, message, support.WriteAdvice(actionErr)...)
	}

	return support.Changed(verb.verb, target, fmt.Sprintf(verb.done, name)), nil
}

// deviceTarget names a device in an action result.
func deviceTarget(device api.Device) support.ActionTarget {
	return support.ActionTarget{Kind: support.TargetDevice, Name: devicesview.DisplayName(device), ID: device.ID, MAC: device.MAC}
}

// countDevices counts devices in words.
func countDevices(count int) string {
	return format.Plural(count, "device", "devices")
}
