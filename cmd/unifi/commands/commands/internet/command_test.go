package internet_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/internet"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{internet.NewCommand(internet.WithApp(application))}
}

func TestInternet(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "lists and changes WAN connections",
			steps: []resourcetest.Step{
				{Args: []string{"internet", "get"}, WantStdout: []string{"NAME", "TYPE", "GROUP", "Nordlicht Fiber", "pppoe", "LTE Backup", "WAN2"}, NotStdout: []string{"WireGuard", "Trusted"}},
				{Args: []string{"wan", "get", "--output", "wide"}, WantStdout: []string{"DNS", "LOAD BALANCE", "9.9.9.9", "failover-only"}},
				{Args: []string{"internet", "set", "LTE Backup", "--dns", "9.9.9.9", "--dry-run"}, WantStdout: []string{"Would update", "wan_dns1: 1.1.1.1", "9.9.9.9"}},
				{Args: []string{"internet", "set", "LTE Backup", "--dns", "9.9.9.9", "--dns2", "149.112.112.112"}, WantStdout: []string{"wan_dns1: 1.1.1.1", "+ wan_dns2: 149.112.112.112"}},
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
