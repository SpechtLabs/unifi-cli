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
				{Args: []string{"wifi", "get"}, WantStdout: []string{"NAME", "SECURITY", "NETWORK", "Nordlicht Guest", "Open", "Guest", "Trusted"}},
				{Args: []string{"ssids", "ls", "--output", "wide"}, WantStdout: []string{"HIDDEN", "CLIENT ISOLATION", "ID"}},
			},
		},
		{
			name: "flags take the words the table shows",
			steps: []resourcetest.Step{
				{Args: []string{"wifi", "create", "Workshop", "--network", "IoT", "--security", "wpa3 personal", "--passphrase-stdin"}, Stdin: "correct horse battery\n"},
				{Args: []string{"wifi", "get", "Workshop", "--output", "json"}, WantStdout: []string{`"type": "WPA3_PERSONAL"`}},
				{Args: []string{"wifi", "get", "Workshop"}, WantStdout: []string{"WPA3 Personal"}, NotStdout: []string{"WPA3_PERSONAL"}},
			},
		},
		{
			name: "a personal security mode needs a passphrase, from standard input only",
			steps: []resourcetest.Step{
				{
					Args: []string{"wifi", "create", "Guests", "--network", "Guest", "--security", "WPA2_PERSONAL"}, WantCode: support.ExitError,
					WantStderr: []string{"The WiFi network needs a WiFi passphrase, and no terminal is attached to ask for it.", "--passphrase-stdin", "never taken from a flag's value"},
				},
				{Args: []string{"wifi", "get", "Guests"}, WantCode: support.ExitError},
				{Args: []string{"wifi", "create", "Guests", "--network", "Guest", "--security", "WPA2_PERSONAL", "--passphrase-stdin"}, Stdin: "short\n", WantCode: support.ExitError, WantStderr: []string{"The WiFi passphrase has 5 characters; it needs 8 to 63."}},
				{Args: []string{"wifi", "create", "Guests", "--network", "Guest", "--security", "WPA2_PERSONAL", "--passphrase-stdin"}, WantCode: support.ExitError, WantStderr: []string{"No WiFi passphrase arrived on standard input."}},
				{Args: []string{"wifi", "create", "Guests", "--network", "Guest", "--security", "WPA2_PERSONAL", "--passphrase", "hunter2hunter2"}, WantCode: support.ExitError},
				{
					Args: []string{"wifi", "create", "Guests", "--network", "Guest", "--security", "WPA2_PERSONAL", "--passphrase-stdin"}, Stdin: "correct horse battery\n",
					WantStdout: []string{`Created the WiFi network "Guests".`}, NotStdout: []string{"correct horse"},
				},
				{Args: []string{"wifi", "get", "Guests", "--output", "yaml", "--show-secrets"}, WantStdout: []string{"passphrase: correct horse battery"}},
				{Args: []string{"wifi", "set", "Guests", "--passphrase-stdin"}, Stdin: "a new and longer passphrase\n", WantStdout: []string{"securityConfiguration.passphrase: <redacted> → <redacted> (changed)"}, NotStdout: []string{"longer passphrase"}},
				{Args: []string{"wifi", "get", "Guests", "--output", "yaml", "--show-secrets"}, WantStdout: []string{"passphrase: a new and longer passphrase"}},
				{Args: []string{"wifi", "set", "Nordlicht Guest", "--security", "WPA3_PERSONAL"}, WantCode: support.ExitError, WantStderr: []string{"needs a WiFi passphrase"}},
				{Args: []string{"wifi", "create", "Open Air", "--network", "Guest", "--security", "OPEN"}, WantStdout: []string{`Created the WiFi network "Open Air".`}},
				// --set-stdin supplies the passphrase just as well, as the
				// refusal of --set advises.
				{Args: []string{"wifi", "create", "Lab3", "--network", "Servers", "--security", "WPA2_PERSONAL", "--set-stdin", "securityConfiguration.passphrase"}, Stdin: "hunter2hunter2", WantStdout: []string{`Created the WiFi network "Lab3".`}},
				{Args: []string{"wifi", "get", "Lab3", "--output", "yaml", "--show-secrets"}, WantStdout: []string{"passphrase: hunter2hunter2"}},
				{Args: []string{"wifi", "create", "Lab4", "--network", "Servers", "--security", "WPA2_PERSONAL", "--set-stdin", "securityConfiguration.passphrase"}, Stdin: "short", WantCode: support.ExitError, WantStderr: []string{"needs 8 to 63"}},
				{Args: []string{"wifi", "create", "--help"}, WantStdout: []string{"--passphrase-stdin", "< passphrase.txt"}},
			},
		},
		{
			name: "--network takes a network name and stores its ID",
			steps: []resourcetest.Step{
				{Args: []string{"wifi", "create", "Workshop", "--network", "iot", "--security", "WPA2_PERSONAL", "--hidden=true", "--passphrase-stdin"}, Stdin: "correct horse battery\n", WantStdout: []string{`Created the WiFi network "Workshop".`}},
				{Args: []string{"wifi", "get", "Workshop"}, WantStdout: []string{"Workshop", "WPA2 Personal", "IoT"}},
				{Args: []string{"wifi", "get", "Workshop", "--output", "json"}, WantStdout: []string{`"type": "SPECIFIC"`, `"networkId": "`, `"hideName": true`}},
				{Args: []string{"wifi", "set", "Workshop", "--network", "Guest"}, WantStdout: []string{`Updated the WiFi network "Workshop".`, "network.networkId"}},
				{Args: []string{"wifi", "get", "Workshop"}, WantStdout: []string{"Guest"}},
				{Args: []string{"wifi", "create", "Nowhere", "--network", "Nope"}, WantCode: support.ExitError, WantStderr: []string{"`--network` names \"Nope\", which does not exist.", "Use one of: Default, Trusted, IoT"}},
				{Args: []string{"wifi", "disable", "Workshop", "--yes"}, WantStdout: []string{`Disabled the WiFi network "Workshop".`}},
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
