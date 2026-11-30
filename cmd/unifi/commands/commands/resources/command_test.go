package resources_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/resources"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{resources.NewCommand(resources.WithApp(application))}
}

func TestResources(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "lists every kind with its command and API",
			steps: []resourcetest.Step{
				{Args: []string{"resources", "get"}, WantStdout: []string{
					"KIND", "COMMAND", "API", "VERBS", "DESCRIPTION",
					"Network", "unifi networks", "official", "FirewallPolicy", "unifi firewall policies",
					"PortProfile", "unifi port-profiles", "internal", "Setting", "get, describe, set, edit",
				}},
				{Args: []string{"api-resources", "ls", "--output", "wide"}, WantStdout: []string{"PLURAL", "PATH", "wifi-broadcasts", "rest/portconf"}},
			},
		},
		{
			name: "filters by API and shows one kind",
			steps: []resourcetest.Step{
				{Args: []string{"resources", "get", "--api", "official"}, WantStdout: []string{"Network", "Voucher"}, NotStdout: []string{"PortProfile", "internal"}},
				{Args: []string{"resources", "get", "--api", "internal"}, WantStdout: []string{"PortProfile"}, NotStdout: []string{"WifiBroadcast"}},
				{Args: []string{"resources", "get", "wifi-broadcasts", "--output", "yaml"}, WantStdout: []string{"kind: WifiBroadcast\n", "command: unifi wifi", "api: official", "- get"}, NotStdout: []string{"- kind:"}},
				{Args: []string{"resources", "get", "wan", "--output", "yaml"}, WantStdout: []string{"kind: Internet\n", "command: unifi internet"}},
				{Args: []string{"resources", "get", "--api", "public"}, WantCode: support.ExitError, WantStderr: []string{`"public" is not an API.`}},
				{Args: []string{"resources", "get", "Nope"}, WantCode: support.ExitError, WantStderr: []string{`"Nope" is not a known kind.`, "Use one of: networks, wifi"}},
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
