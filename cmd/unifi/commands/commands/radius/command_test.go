package radius_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/radius"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{radius.NewCommand(radius.WithApp(application))}
}

func TestRadius(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "lists and changes profiles",
			steps: []resourcetest.Step{
				{Args: []string{"radius", "get"}, WantStdout: []string{"NAME", "AUTH SERVERS", "Default", "192.168.1.1:1812"}},
				{Args: []string{"radius", "set", "Default", "--vlan=false"}, WantStdout: []string{"vlan_enabled: true", "false"}},
				{Args: []string{"radius", "create", "Office", "--builtin-server=false", "--set", "auth_servers=[{ip: 192.168.40.5, port: 1812}]"}, WantStdout: []string{`Created the RADIUS profile "Office".`}},
				{Args: []string{"radius", "describe", "Office"}, WantStdout: []string{"RadiusProfile", "auth_servers", "192.168.40.5:1812"}},
				{Args: []string{"radius", "delete", "Office", "--yes"}},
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
