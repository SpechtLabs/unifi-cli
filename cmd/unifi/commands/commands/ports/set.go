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
		ValidArgsFunction: completion.DevicePorts(opts.application),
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

	if cfg.disable {
		if uplinkErr := chosen.requireNotUplink(cfg.force, "disable"); uplinkErr != nil {
			return uplinkErr
		}

		question := fmt.Sprintf("Disable %s of %s? Whatever is connected to it goes offline.", chosen.portsLabel(), chosen.device.Name)
		if confirmErr := scope.Confirm(question); confirmErr != nil {
			return confirmErr
		}
	}

	if applyErr := chosen.apply(scope, patch); applyErr != nil {
		return applyErr
	}

	return chosen.report(scope, changes)
}

// patch builds the port patch from the flags that were given, along with a
// sentence per change.
func (cfg *setConfig) patch(cmd *cobra.Command, chosen target) (api.PortPatch, []string, humane.Error) {
	flags := cmd.Flags()
	port := chosen.ports[0]
	where := fmt.Sprintf("port %d on %s", port.Idx, chosen.device.Name)
	patch := api.PortPatch{}
	changes := []string{}

	if flags.Changed(flagName) {
		name := strings.TrimSpace(cfg.name)
		if nameErr := query.CheckPortName(chosen.device, port, name); nameErr != nil {
			return api.PortPatch{}, nil, nameErr
		}

		patch.Name = &name
		changes = append(changes, fmt.Sprintf("Renamed %s to %q.", where, name))
	}

	if flags.Changed(flagPoE) {
		mode, modeErr := query.ParsePoEMode(cfg.poe)
		if modeErr != nil {
			return api.PortPatch{}, nil, modeErr
		}

		if poeErr := chosen.requirePoE(); poeErr != nil {
			return api.PortPatch{}, nil, poeErr
		}

		patch.PoEMode = &mode
		changes = append(changes, fmt.Sprintf("Set PoE of %s to %s.", where, poeWord(mode)))
	}

	if flags.Changed(flagProfile) {
		profile := cfg.profile
		patch.Profile = &profile
		changes = append(changes, fmt.Sprintf("Assigned the port profile %q to %s.", profile, where))
	}

	if flags.Changed(flagNetwork) {
		network := cfg.network
		patch.NativeNetwork = &network
		changes = append(changes, fmt.Sprintf("Set the native network of %s to %q.", where, network))
	}

	if cfg.enable || cfg.disable {
		enabled := cfg.enable
		patch.Enabled = &enabled

		verb := "Disabled"
		if enabled {
			verb = "Enabled"
		}

		changes = append(changes, fmt.Sprintf("%s %s.", verb, where))
	}

	return patch, changes, nil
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
	return &cobra.Command{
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
		ValidArgsFunction: completion.DevicePorts(opts.application),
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

			if applyErr := chosen.apply(scope, api.PortPatch{Name: &name}); applyErr != nil {
				return applyErr
			}

			return chosen.report(scope, []string{
				fmt.Sprintf("Renamed port %d on %s to %q.", chosen.ports[0].Idx, chosen.device.Name, name),
			})
		},
	}
}
