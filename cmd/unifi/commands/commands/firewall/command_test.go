package firewall_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/firewall"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{firewall.NewCommand(firewall.WithApp(application))}
}

func TestFirewall(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "policies show zones by name and take them by name",
			steps: []resourcetest.Step{
				{Args: []string{"firewall", "policies", "get"}, WantStdout: []string{"ACTION", "SOURCE", "DESTINATION", "Block IoT to Internal", "Block", "Internal", "Hotspot"}},
				{Args: []string{"firewall", "policies", "create", "Allow Servers to IoT", "--action", "ALLOW", "--source", "Servers", "--destination", "IoT", "--logging=true"}, WantStdout: []string{`Created the firewall policy "Allow Servers to IoT".`}},
				{Args: []string{"firewall", "policies", "get", "Allow Servers to IoT"}, WantStdout: []string{"Allow", "Servers", "IoT"}},
				{Args: []string{"firewall", "policies", "describe", "Allow Servers to IoT"}, WantStdout: []string{"FirewallPolicy", "Source", "Zone", "Servers", "Logging"}},
				{Args: []string{"fw", "policy", "disable", "Allow Servers to IoT", "--yes"}, WantStdout: []string{`Disabled the firewall policy "Allow Servers to IoT".`}},
				{Args: []string{"firewall", "policies", "delete", "Allow Servers to IoT", "--yes"}},
			},
		},
		{
			name: "zones list their networks by name",
			steps: []resourcetest.Step{
				{Args: []string{"firewall", "zones", "get"}, WantStdout: []string{"NETWORKS", "Internal", "Default, Trusted, Management"}},
				{Args: []string{"firewall", "zones", "create", "Lab", "--networks", "Servers,IoT"}, WantStdout: []string{`Created the firewall zone "Lab".`}},
				{Args: []string{"firewall", "zones", "get", "Lab"}, WantStdout: []string{"Servers, IoT"}},
				{Args: []string{"firewall", "zones", "set", "Lab", "--networks", "Bogus"}, WantCode: support.ExitError, WantStderr: []string{"`--networks` names \"Bogus\""}},
			},
		},
		{
			name: "groups are a legacy kind",
			steps: []resourcetest.Step{
				{Args: []string{"firewall", "groups", "get"}, WantStdout: []string{"TYPE", "MEMBERS", "RFC1918", "Address group", "10.0.0.0/8"}},
				{Args: []string{"firewall", "groups", "create", "Printers", "--type", "address-group", "--members", "192.168.10.40,192.168.10.41"}},
				{Args: []string{"firewall", "groups", "get", "Printers", "--output", "json"}, WantStdout: []string{`"group_type": "address-group"`, `"192.168.10.41"`}},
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
