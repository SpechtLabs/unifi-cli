package portforwards_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/portforwards"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{portforwards.NewCommand(portforwards.WithApp(application))}
}

func TestPortForwards(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "ports stay text, as the controller keeps them",
			steps: []resourcetest.Step{
				{Args: []string{"port-forwards", "get"}, WantStdout: []string{"PROTOCOL", "WAN PORT", "FORWARD TO", "Minecraft", "TCP/UDP", "25565"}},
				{Args: []string{"pf", "create", "Plex", "--protocol", "tcp", "--port", "32400", "--to", "192.168.40.10", "--to-port", "32400"}, WantStdout: []string{`Created the port forward "Plex".`}},
				{Args: []string{"pf", "set", "Plex", "--set", "dst_port=32401"}, WantStdout: []string{"dst_port: 32400", "32401"}},
				{Args: []string{"pf", "get", "Plex", "--output", "json"}, WantStdout: []string{`"dst_port": "32401"`, `"fwd_port": "32400"`}},
				{Args: []string{"pf", "enable", "Minecraft"}, WantStdout: []string{`Enabled the port forward "Minecraft".`}},
				{Args: []string{"pf", "get", "--filter", "enabled=false"}, WantStdout: []string{"No port forwards found."}},
				{Args: []string{"pf", "set", "Plex", "--protocol", "TCP/UDP"}, WantStdout: []string{"proto: tcp → tcp_udp"}},
				{Args: []string{"pf", "set", "Plex", "--protocol", "sctp"}, WantCode: support.ExitError, WantStderr: []string{"Use one of: tcp, udp, tcp_udp."}},
				{Args: []string{"pf", "delete", "Plex", "--yes"}},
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
