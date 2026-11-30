package ddns_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/ddns"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{ddns.NewCommand(ddns.WithApp(application))}
}

func TestDDNS(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "entries are named by their hostname",
			steps: []resourcetest.Step{
				{Args: []string{"ddns", "get"}, WantStdout: []string{"HOSTNAME", "SERVICE", "INTERFACE", "home.example.net", "cloudflare"}},
				{Args: []string{"ddns", "create", "lab.example.net", "--service", "dyndns", "--interface", "wan2", "--login", "lab"}, WantStdout: []string{`Created the dynamic DNS entry "lab.example.net".`}},
				{Args: []string{"ddns", "set", "lab.example.net", "--interface", "wan"}, WantStdout: []string{"interface: wan2", "wan"}},
				{Args: []string{"dynamic-dns", "get", "lab.example.net", "--output", "yaml"}, WantStdout: []string{"kind: DynamicDNS", "name: lab.example.net", "service: dyndns"}},
				{Args: []string{"ddns", "delete", "lab.example.net", "--yes"}},
				{Args: []string{"ddns", "describe"}, WantCode: support.ExitError, WantStderr: []string{"<hostname>"}},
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
