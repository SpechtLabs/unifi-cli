package ports

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/query"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// The verbs as action results name them.
const (
	verbSet     = "set"
	verbRename  = "rename"
	verbPoE     = "poe"
	verbCycle   = "cycle"
	verbEnable  = "enable"
	verbDisable = "disable"
)

// The flags of `unifi ports set`.
const (
	flagName    = "name"
	flagPoE     = "poe"
	flagEnable  = "enable"
	flagDisable = "disable"
	flagProfile = "profile"
	flagNetwork = "network"
	flagForce   = "force"
)

// setConfig holds the flags of `unifi ports set`.
type setConfig struct {
	name    string
	poe     string
	enable  bool
	disable bool
	profile string
	network string
	force   bool

	application *app.App
}

// newSetCommand returns `unifi ports set`.
func newSetCommand(opts *options) *cobra.Command {
	cfg := &setConfig{application: opts.application}

	cmd := &cobra.Command{
		Use:   "set <device> <port>",
		Short: "Change a port: name, PoE, profile, network, on or off",
		Long: "Change the configuration of one port. Name the port by its name or its\n" +
			"number and pass a flag for everything that should change; whatever you\n" +
			"leave out stays as it is.\n\n" +
			"PoE modes: " + strings.Join(query.PoEModes(), ", ") + ". Disabling a port asks for confirmation, and\n" +
			"disabling a device's uplink is refused unless you pass --force.",
		Example: "  unifi ports set \"Core Switch\" 5 --name Printer\n" +
			"  unifi ports set \"Core Switch\" NAS --poe off\n" +
			"  unifi ports set \"Core Switch\" 8 --name \"Camera Porch\" --profile IoT --poe auto\n" +
			"  unifi ports set \"Office Switch\" 7 --network Trusted\n" +
			"  unifi ports set \"Garage Switch\" \"Old Printer\" --enable",
		Args:              support.ExactArgs("device", "port"),
		ValidArgsFunction: completion.SwitchPorts(opts.application),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSet(cmd, cfg, args[0], args[1])
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&cfg.name, flagName, "", "new name of the port")
	flags.StringVar(&cfg.poe, flagPoE, "", "PoE mode: "+strings.Join(query.PoEModes(), ", "))
	flags.BoolVar(&cfg.enable, flagEnable, false, "enable the port")
	flags.BoolVar(&cfg.disable, flagDisable, false, "disable the port")
	flags.StringVar(&cfg.profile, flagProfile, "", "port profile to assign")
	flags.StringVar(&cfg.network, flagNetwork, "", "native network of the port")
	flags.BoolVar(&cfg.force, flagForce, false, "allow disabling the device's uplink port")
	support.AddYesFlag(cmd)

	cmd.MarkFlagsMutuallyExclusive(flagEnable, flagDisable)
	_ = cmd.RegisterFlagCompletionFunc(flagName, completion.None)
	_ = cmd.RegisterFlagCompletionFunc(flagPoE, completion.Fixed(query.PoEModes()...))
	_ = cmd.RegisterFlagCompletionFunc(flagProfile, resources(opts.application, resource.KindPortProfile))
	_ = cmd.RegisterFlagCompletionFunc(flagNetwork, resources(opts.application, resource.KindNetwork))

	return cmd
}

// resources completes the names of the objects of a configuration kind.
func resources(application *app.App, kind api.Kind) completion.Func {
	descriptor, known := application.Registry().Lookup(string(kind))
	if !known {
		return completion.None
	}

	return completion.Resources(application, descriptor)
}

// runSet patches one port.
func runSet(cmd *cobra.Command, cfg *setConfig, deviceReference, portReference string) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	flags := cmd.Flags()
	if !flags.Changed(flagName) && !flags.Changed(flagPoE) && !flags.Changed(flagProfile) &&
		!flags.Changed(flagNetwork) && !cfg.enable && !cfg.disable {
		return humane.New("Nothing to change: no setting was given.",
			"Pass at least one of `--name`, `--poe`, `--profile`, `--network`, `--enable` or `--disable`.",
			fmt.Sprintf("For example `unifi ports set %q %q --name Printer`.", deviceReference, portReference))
	}

	chosen, targetErr := resolveTarget(scope, deviceReference, portReference)
	if targetErr != nil {
		return targetErr
	}

	patch, changes, patchErr := cfg.patch(cmd, chosen)
	if patchErr != nil {
		return patchErr
	}

	if len(changes) == 0 {
		return chosen.unchanged(scope, verbSet,
			fmt.Sprintf("%s of %s already is configured that way.", format.Sentence(chosen.portsLabel()), chosen.device.Name))
	}

	if cutErr := cfg.confirmCut(scope, chosen, patch); cutErr != nil {
		return cutErr
	}

	if applyErr := chosen.apply(scope, patch); applyErr != nil {
		return applyErr
	}

	return chosen.report(scope, verbSet, changes)
}

// confirmCut guards the changes of a patch that take a port down: disabling
// it, and turning off PoE that something is powered by. The uplink is never
// disabled without --force, and a port that is live is not cut without a
// question.
func (cfg *setConfig) confirmCut(scope *support.Scope, chosen target, patch api.PortPatch) humane.Error {
	port := chosen.ports[0]
	disables := patch.Enabled != nil && !*patch.Enabled
	cutsPower := patch.PoEMode != nil && *patch.PoEMode == api.PoEOff && port.PoEActive

	if disables {
		if uplinkErr := chosen.requireNotUplink(cfg.force, "disable"); uplinkErr != nil {
			return uplinkErr
		}
	}

	switch {
	case disables && chosen.live():
		return scope.Confirm(fmt.Sprintf("Disable %s of %s? Whatever is connected to it goes offline.", chosen.portsLabel(), chosen.device.Name))
	case cutsPower:
		return scope.Confirm(fmt.Sprintf("Turn PoE off on %s of %s? What it powers goes dark.", chosen.portsLabel(), chosen.device.Name))
	}

	return nil
}

// draft is a port patch in the making: the patch and a sentence per change
// it makes. A setting that already has the wanted value is left out of
// both.
type draft struct {
	patch   api.PortPatch
	changes []string

	// port is the port as it is, and where names it in a sentence.
	port  api.Port
	where string
}

// patch builds the port patch from the flags that were given, along with a
// sentence per change.
func (cfg *setConfig) patch(cmd *cobra.Command, chosen target) (api.PortPatch, []string, humane.Error) {
	flags := cmd.Flags()
	port := chosen.ports[0]
	built := &draft{port: port, where: fmt.Sprintf("port %d on %s", port.Idx, chosen.device.Name), changes: []string{}}

	if flags.Changed(flagName) {
		if nameErr := built.rename(chosen, cfg.name); nameErr != nil {
			return api.PortPatch{}, nil, nameErr
		}
	}

	if flags.Changed(flagPoE) {
		if poeErr := built.power(chosen, cfg.poe); poeErr != nil {
			return api.PortPatch{}, nil, poeErr
		}
	}

	if flags.Changed(flagProfile) {
		built.assign(cfg.profile, port.Profile, &built.patch.Profile, "Assigned the port profile %q to %s.")
	}

	if flags.Changed(flagNetwork) {
		built.assignNetwork(cfg.network)
	}

	if cfg.enable || cfg.disable {
		built.enable(cfg.enable)
	}

	return built.patch, built.changes, nil
}

// rename drafts a new name, after checking that it keeps identifying one
// port.
func (draft *draft) rename(chosen target, wanted string) humane.Error {
	name := strings.TrimSpace(wanted)
	if nameErr := query.CheckPortName(chosen.device, draft.port, name); nameErr != nil {
		return nameErr
	}

	if name != draft.port.Name {
		draft.patch.Name = &name
		draft.changes = append(draft.changes, fmt.Sprintf("Renamed %s to %q.", draft.where, name))
	}

	return nil
}

// power drafts a PoE mode, after checking that the port can supply power.
func (draft *draft) power(chosen target, wanted string) humane.Error {
	mode, modeErr := query.ParsePoEMode(wanted)
	if modeErr != nil {
		return modeErr
	}

	if poeErr := chosen.requirePoE(); poeErr != nil {
		return poeErr
	}

	if mode != currentPoE(draft.port) {
		draft.patch.PoEMode = &mode
		draft.changes = append(draft.changes, fmt.Sprintf("Set PoE of %s to %s.", draft.where, poeWord(mode)))
	}

	return nil
}

// assign drafts a named setting whose sentence names the value before the
// port, such as the port profile.
func (draft *draft) assign(wanted, current string, field **string, sentence string) {
	if strings.EqualFold(wanted, current) {
		return
	}

	*field = &wanted
	draft.changes = append(draft.changes, fmt.Sprintf(sentence, wanted, draft.where))
}

// assignNetwork drafts the native network.
func (draft *draft) assignNetwork(wanted string) {
	if strings.EqualFold(wanted, draft.port.NativeNetwork) {
		return
	}

	draft.patch.NativeNetwork = &wanted
	draft.changes = append(draft.changes, fmt.Sprintf("Set the native network of %s to %q.", draft.where, wanted))
}

// enable drafts turning the port on or off.
func (draft *draft) enable(enabled bool) {
	if enabled == draft.port.Enabled {
		return
	}

	draft.patch.Enabled = &enabled

	verb := "Disabled"
	if enabled {
		verb = "Enabled"
	}

	draft.changes = append(draft.changes, fmt.Sprintf("%s %s.", verb, draft.where))
}

// currentPoE returns the PoE mode a port is in; controllers leave the mode
// of a port that was never configured empty, which means auto.
func currentPoE(port api.Port) api.PoEMode {
	if port.PoEMode == "" {
		return api.PoEAuto
	}

	return port.PoEMode
}

// poeWord names a PoE mode the way the flags do.
func poeWord(mode api.PoEMode) string {
	if mode == api.PoE24V {
		return "24v"
	}

	return string(mode)
}

// newRenameCommand returns `unifi ports rename`.
func newRenameCommand(opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rename <device> <port> <new name>",
		Short: "Give a port a new name",
		Long: "Rename one port. It is the short form of\n" +
			"`unifi ports set <device> <port> --name <new name>`.\n\n" +
			"Ports are managed by name, so a name has to identify one port: a name\n" +
			"another port of the device already has is refused, and so is a name that\n" +
			"reads as another port's number, such as `5` or `port 5`.",
		Example: "  unifi ports rename \"Core Switch\" 5 Printer\n" +
			"  unifi ports rename \"Core Switch\" Printer \"Printer Hallway\"",
		Args:              support.ExactArgs("device", "port", "new name"),
		ValidArgsFunction: completion.SwitchPorts(opts.application),
		RunE: func(cmd *cobra.Command, args []string) error {
			scope, scopeErr := support.Begin(cmd, opts.application)
			if scopeErr != nil {
				return scopeErr
			}

			chosen, targetErr := resolveTarget(scope, args[0], args[1])
			if targetErr != nil {
				return targetErr
			}

			name := strings.TrimSpace(args[2])
			if nameErr := query.CheckPortName(chosen.device, chosen.ports[0], name); nameErr != nil {
				return nameErr
			}

			if name == chosen.ports[0].Name {
				return chosen.unchanged(scope, verbRename,
					fmt.Sprintf("%s of %s already has that name.", format.Sentence(portLabel(chosen.ports[0])), chosen.device.Name))
			}

			if applyErr := chosen.apply(scope, api.PortPatch{Name: &name}); applyErr != nil {
				return applyErr
			}

			return chosen.report(scope, verbRename, []string{
				fmt.Sprintf("Renamed port %d on %s to %q.", chosen.ports[0].Idx, chosen.device.Name, name),
			})
		},
	}

	support.AddYesFlag(cmd)

	return cmd
}
