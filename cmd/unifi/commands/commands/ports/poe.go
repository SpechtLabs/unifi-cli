package ports

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// The actions of `unifi ports poe`.
const (
	poeOn    = "on"
	poeOff   = "off"
	poeAuto  = "auto"
	poeCycle = "cycle"
)

// portsHelp explains how several ports are named.
const portsHelp = "Name one port by its name or number, or several at once as a list\n" +
	"(`5,6,7`), a range (`5-8`) or a mix (`1-4,NAS`)."

// newPoECommand returns `unifi ports poe`.
func newPoECommand(opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "poe <device> <ports> <on|off|auto|cycle>",
		Short: "Turn PoE on or off, or power-cycle what a port powers",
		Long: "Control Power over Ethernet on one or more ports.\n\n" +
			"  on, auto  supply power when a PoE device asks for it\n" +
			"  off       stop supplying power\n" +
			"  cycle     cut the power for a moment, restarting the powered device\n\n" +
			portsHelp + "\n\n" +
			"Cutting power to a port that is powering something asks for\n" +
			"confirmation; a port that already is in the wanted mode is left alone.",
		Example: "  unifi ports poe \"Core Switch\" \"Camera Driveway\" off\n" +
			"  unifi ports poe \"Core Switch\" 9 on\n" +
			"  unifi ports poe \"Core Switch\" 9-12 off --yes\n" +
			"  unifi ports poe \"Core Switch\" 5,6,7 auto\n" +
			"  unifi ports poe \"Core Switch\" \"AP Living Room\" cycle",
		Args:              support.ExactArgs("device", "ports", "on|off|auto|cycle"),
		ValidArgsFunction: devicePortsThen(opts.application, poeOn, poeOff, poeAuto, poeCycle),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPoE(cmd, opts, args[0], args[1], args[2])
		},
	}

	support.AddYesFlag(cmd)

	return cmd
}

// newCycleCommand returns `unifi ports cycle`.
func newCycleCommand(opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cycle <device> <ports>",
		Short: "Power-cycle the PoE device on a port",
		Long: "Cut the PoE power of one or more ports for a moment, which restarts the\n" +
			"camera, access point or phone they power. It is the short form of\n" +
			"`unifi ports poe <device> <ports> cycle`.\n\n" + portsHelp,
		Example: "  unifi ports cycle \"Core Switch\" \"AP Living Room\"\n" +
			"  unifi ports cycle \"Core Switch\" 9-11 --yes",
		Args:              support.ExactArgs("device", "ports"),
		ValidArgsFunction: completion.SwitchPorts(opts.application),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPoE(cmd, opts, args[0], args[1], poeCycle)
		},
	}

	support.AddYesFlag(cmd)

	return cmd
}

// runPoE switches the PoE mode of ports or power-cycles them.
func runPoE(cmd *cobra.Command, opts *options, deviceReference, spec, action string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	wanted := strings.ToLower(strings.TrimSpace(action))

	switch wanted {
	case poeOn, poeOff, poeAuto, poeCycle:
	default:
		return humane.New(fmt.Sprintf("%q is not a PoE action.", action),
			"Use `on` (or `auto`), `off` or `cycle`.",
			"Other PoE modes are set with `unifi ports set <device> <port> --poe passthrough|24v`.")
	}

	chosen, targetErr := resolveTargets(scope, deviceReference, spec)
	if targetErr != nil {
		return targetErr
	}

	if poeErr := chosen.requirePoE(); poeErr != nil {
		return poeErr
	}

	if wanted == poeCycle {
		return chosen.cycle(scope)
	}

	mode := api.PoEAuto
	if wanted == poeOff {
		mode = api.PoEOff
	}

	state := "on (auto)"
	if mode == api.PoEOff {
		state = "off"
	}

	changing := chosen.only(func(port api.Port) bool { return currentPoE(port) != mode })
	if len(changing.ports) == 0 {
		return chosen.unchanged(scope, verbPoE,
			fmt.Sprintf("PoE already is %s on %s of %s.", state, chosen.portsLabel(), chosen.device.Name))
	}

	// Only cutting power that something runs on is worth a question.
	if mode == api.PoEOff && changing.powering() {
		question := fmt.Sprintf("Turn PoE off on %s of %s? What it powers goes dark.", changing.portsLabel(), changing.device.Name)
		if confirmErr := scope.Confirm(question); confirmErr != nil {
			return confirmErr
		}
	}

	if applyErr := changing.apply(scope, api.PortPatch{PoEMode: &mode}); applyErr != nil {
		return applyErr
	}

	return changing.report(scope, verbPoE, []string{
		fmt.Sprintf("Turned PoE %s on %s of %s.", state, changing.portsLabel(), changing.device.Name),
	})
}

// powering reports whether any targeted port currently delivers power.
func (target target) powering() bool {
	for _, port := range target.ports {
		if port.PoEActive {
			return true
		}
	}

	return false
}

// cycle power-cycles the PoE output of the target's ports after confirmation.
func (target target) cycle(scope *support.Scope) humane.Error {
	for _, port := range target.ports {
		if port.PoEMode == api.PoEOff {
			return humane.New(
				fmt.Sprintf("PoE is off on %s of %q, so there is nothing to power-cycle.", portLabel(port), target.device.Name),
				fmt.Sprintf("Turn it on with `unifi ports poe %q %d on`.", target.device.Name, port.Idx))
		}
	}

	// A port that powers nothing has nothing to restart, and nothing to ask
	// about.
	if target.powering() {
		question := fmt.Sprintf("Power-cycle %s of %s? What it powers restarts.", target.portsLabel(), target.device.Name)
		if confirmErr := scope.Confirm(question); confirmErr != nil {
			return confirmErr
		}
	}

	for _, port := range target.ports {
		if cycleErr := target.session.Client.CyclePort(scope.Context(), target.session.Site, target.device, port.Idx); cycleErr != nil {
			return humane.Wrap(cycleErr, fmt.Sprintf("%s of %q could not be power-cycled.", format.Sentence(portLabel(port)), target.device.Name),
				support.WriteAdvice(cycleErr)...)
		}
	}

	return target.report(scope, verbCycle, []string{
		fmt.Sprintf("Power-cycled %s of %s.", target.portsLabel(), target.device.Name),
	}, "The powered device needs a minute to boot.")
}
