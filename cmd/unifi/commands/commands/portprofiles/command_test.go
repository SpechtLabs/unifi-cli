package portprofiles_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/portprofiles"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{portprofiles.NewCommand(portprofiles.WithApp(application))}
}

func TestPortProfiles(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "round trip on the internal API: create, read, update, delete",
			steps: []resourcetest.Step{
				{Args: []string{"port-profiles", "get"}, WantStdout: []string{"NAME", "FORWARD", "POE", "Disabled"}},
				{Args: []string{"port-profiles", "create", "Cameras", "--forward", "native", "--poe", "auto", "--set", "stp_port_mode=true"}, WantStdout: []string{`Created the port profile "Cameras".`}},
				{Args: []string{"port-profiles", "get", "Cameras", "--output", "json"}, WantStdout: []string{`"kind": "PortProfile"`, `"forward": "native"`, `"poe_mode": "auto"`, `"stp_port_mode": true`}},
				{Args: []string{"port-profiles", "set", "Cameras", "--poe", "off", "--isolation=true"}, WantStdout: []string{`Updated the port profile "Cameras".`, "poe_mode: auto", "off", "+ isolation: true"}},
				{Args: []string{"port-profiles", "describe", "Cameras"}, WantStdout: []string{"Cameras · PortProfile", "internal API", "PoE", "off", "Carries", "Native"}, NotStdout: []string{"Off", "Auto"}},
				{Args: []string{"port-profile", "rm", "Cameras", "--yes"}, WantStdout: []string{`Deleted the port profile "Cameras".`}},
				{Args: []string{"port-profiles", "get", "Cameras"}, WantCode: support.ExitError, WantStderr: []string{`There is no port profile "Cameras"`}},
			},
		},
		{
			name: "the native network reads as a name and locked profiles stay",
			steps: []resourcetest.Step{
				{Args: []string{"port-profiles", "get", "--output", "wide"}, WantStdout: []string{"NATIVE NETWORK", "Trusted", "IoT", "Management"}},
				{Args: []string{"port-profiles", "delete", "All", "--yes"}, WantCode: support.ExitError, WantStderr: []string{`The port profile "All" cannot be deleted`}},
			},
		},
		{
			name: "PoE is spelled the way the port views spell it",
			steps: []resourcetest.Step{
				{Args: []string{"port-profiles", "create", "--help"}, WantStdout: []string{"PoE mode, such as auto, off, passthrough, 24v"}, NotStdout: []string{"pasv24"}},
				{Args: []string{"port-profiles", "create", "Legacy", "--poe", "24v"}},
				{Args: []string{"port-profiles", "get", "Legacy", "--output", "json"}, WantStdout: []string{`"poe_mode": "pasv24"`}},
				{Args: []string{"port-profiles", "set", "Legacy", "--poe", "off"}},
				{Args: []string{"port-profiles", "set", "Legacy", "--poe", "pasv24"}, WantStdout: []string{"poe_mode: off → pasv24"}},
				{Args: []string{"port-profiles", "get", "Legacy"}, WantStdout: []string{"24v"}},
			},
		},
		{
			name: "has no enable or disable",
			steps: []resourcetest.Step{
				{Args: []string{"port-profiles", "enable", "All"}, WantCode: support.ExitError, WantStderr: []string{`"enable" is not a command of`}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			resourcetest.Run(t, clitest.New(t), build, tc.steps...)
		})
	}
}
