package wifi_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/wifi"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{wifi.NewCommand(wifi.WithApp(application))}
}

func TestWifi(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "shows the network by name instead of by ID",
			steps: []resourcetest.Step{
				{Args: []string{"wifi", "get"}, WantStdout: []string{"NAME", "SECURITY", "NETWORK", "Nordlicht Guest", "OPEN", "Guest", "Trusted"}},
				{Args: []string{"ssids", "ls", "--output", "wide"}, WantStdout: []string{"HIDDEN", "CLIENT ISOLATION", "ID"}},
			},
		},
		{
			name: "--network takes a network name and stores its ID",
			steps: []resourcetest.Step{
				{Args: []string{"wifi", "create", "Workshop", "--network", "iot", "--security", "WPA2_PERSONAL", "--hidden=true"}, WantStdout: []string{`Created the WiFi network "Workshop".`}},
				{Args: []string{"wifi", "get", "Workshop"}, WantStdout: []string{"Workshop", "WPA2_PERSONAL", "IoT"}},
				{Args: []string{"wifi", "get", "Workshop", "--output", "json"}, WantStdout: []string{`"type": "SPECIFIC"`, `"networkId": "`, `"hideName": true`}},
				{Args: []string{"wifi", "set", "Workshop", "--network", "Guest"}, WantStdout: []string{`Updated the WiFi network "Workshop".`, "network.networkId"}},
				{Args: []string{"wifi", "get", "Workshop"}, WantStdout: []string{"Guest"}},
				{Args: []string{"wifi", "create", "Nowhere", "--network", "Nope"}, WantCode: support.ExitError, WantStderr: []string{"`--network` names \"Nope\", which does not exist.", "Use one of: Default, Trusted, IoT"}},
				{Args: []string{"wifi", "disable", "Workshop"}, WantStdout: []string{`Disabled the WiFi network "Workshop".`}},
				{Args: []string{"wifi", "delete", "Workshop", "--yes"}},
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
