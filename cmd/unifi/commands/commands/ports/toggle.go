package ports

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// toggleConfig holds the flags of `unifi ports disable`.
type toggleConfig struct {
	force bool
}

// newToggleCommand returns `unifi ports enable` or `unifi ports disable`.
func newToggleCommand(opts *options, enable bool) *cobra.Command {
	cfg := &toggleConfig{}

	cmd := &cobra.Command{
		Use:   "enable <device> <ports>",
		Short: "Turn ports back on",
		Long:  "Enable one or more ports that were disabled.\n\n" + portsHelp,
		Example: "  unifi ports enable \"Garage Switch\" \"Old Printer\"\n" +
			"  unifi ports enable \"Core Switch\" 20-24",
		Args:              support.ExactArgs("device", "ports"),
		ValidArgsFunction: completion.SwitchPorts(opts.application),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runToggle(cmd, opts, cfg, enable, args[0], args[1])
		},
	}

	support.AddYesFlag(cmd)

	if enable {
		return cmd
	}

	cmd.Use = "disable <device> <ports>"
	cmd.Short = "Turn ports off"
	cmd.Long = "Disable one or more ports. Whatever is connected to them goes offline,\n" +
		"so the command asks for confirmation when a port has link or delivers\n" +
		"power; ports nothing hangs on are disabled without a question.\n\n" + portsHelp + "\n\n" +
		"Disabling the port a device reaches the network through would cut the\n" +
		"device off for good, so it is refused unless you pass --force."
	cmd.Example = "  unifi ports disable \"Core Switch\" Spare\n" +
		"  unifi ports disable \"Core Switch\" 20-24 --yes"

	cmd.Flags().BoolVar(&cfg.force, flagForce, false, "allow disabling the device's uplink port")

	return cmd
}

// runToggle enables or disables ports.
func runToggle(cmd *cobra.Command, opts *options, cfg *toggleConfig, enable bool, deviceReference, spec string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	chosen, targetErr := resolveTargets(scope, deviceReference, spec)
	if targetErr != nil {
		return targetErr
	}

	verb, word := verbEnable, "Enabled"
	if !enable {
		verb, word = verbDisable, "Disabled"
	}

	changing := chosen.only(func(port api.Port) bool { return port.Enabled != enable })
	if len(changing.ports) == 0 {
		return chosen.unchanged(scope, verb,
			fmt.Sprintf("%s of %s already %s %s.", format.Sentence(chosen.portsLabel()), chosen.device.Name,
				isOrAre(len(chosen.ports)), strings.ToLower(word)))
	}

	if !enable {
		if uplinkErr := changing.requireNotUplink(cfg.force, "disable"); uplinkErr != nil {
			return uplinkErr
		}

		// A port nothing hangs on can go down without a question.
		if changing.live() {
			question := fmt.Sprintf("Disable %s of %s? Whatever is connected goes offline.", changing.portsLabel(), changing.device.Name)
			if confirmErr := scope.Confirm(question); confirmErr != nil {
				return confirmErr
			}
		}
	}

	if applyErr := changing.apply(scope, api.PortPatch{Enabled: &enable}); applyErr != nil {
		return applyErr
	}

	return changing.report(scope, verb, []string{
		fmt.Sprintf("%s %s of %s.", word, changing.portsLabel(), changing.device.Name),
	})
}

// isOrAre picks the verb form for a number of ports.
func isOrAre(count int) string {
	if count == 1 {
		return "is"
	}

	return "are"
}
