package knownclients_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/knownclients"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{knownclients.NewCommand(knownclients.WithApp(application))}
}

func TestKnownClients(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "records are named by MAC address",
			steps: []resourcetest.Step{
				{Args: []string{"known-clients", "get"}, WantStdout: []string{"MAC", "ALIAS", "FIXED IP", "BLOCKED", "NAS", "192.168.40.10"}},
				{Args: []string{"known-clients", "get", "--filter", "blocked", "--output", "wide"}, WantStdout: []string{"Unknown ESP Device", "NOTE", "Showed up unannounced"}, NotStdout: []string{"Kindle"}},
				{Args: []string{"known-clients", "get", "--filter", `name == "Kindle"`, "--output", "json"}, WantStdout: []string{`"kind": "KnownClient"`, `"mac": "02:5e:18:7c:3e:af"`}},
				{Args: []string{"known-clients", "set", "02:5e:18:7c:3e:af", "--alias", "E-Reader", "--fixed-ip", "192.168.10.77", "--note", "Lives on the couch"}, WantStdout: []string{"name: Kindle", "E-Reader", "+ fixed_ip: 192.168.10.77", "+ use_fixedip: true", "+ note: Lives on the couch", "+ noted: true"}},
				{Args: []string{"known-client", "describe", "02:5E:18:7C:3E:AF"}, WantStdout: []string{"KnownClient", "internal API", "E-Reader", "192.168.10.77"}},
				{Args: []string{"known-clients", "describe"}, WantCode: support.ExitError, WantStderr: []string{"<mac>"}},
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
