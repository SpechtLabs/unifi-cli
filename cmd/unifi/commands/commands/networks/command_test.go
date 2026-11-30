package networks_test

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/networks"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{networks.NewCommand(networks.WithApp(application))}
}

func TestNetworks(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "lists networks as a table",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "get"}, WantStdout: []string{"NAME", "VLAN", "SUBNET", "IoT", "192.168.20.1/24"}, NotStdout: []string{"ISOLATION", "DHCP RANGE"}},
				{Args: []string{"vlans", "ls", "--output", "wide"}, WantStdout: []string{"ISOLATION", "INTERNET", "DHCP RANGE", "192.168.20.100 - 192.168.20.254", "Server", "ID"}},
				{Args: []string{"networks", "get", "IoT"}, WantStdout: []string{"IoT"}, NotStdout: []string{"Guest"}},
			},
		},
		{
			name: "round trip on the official API: create, read, update, delete",
			steps: []resourcetest.Step{
				{
					Args:       []string{"networks", "create", "Cameras", "--vlan", "50", "--subnet", "192.168.50.0/24", "--set", "isolationEnabled=true"},
					WantStdout: []string{`Created the network "Cameras".`, "unifi networks describe Cameras"},
				},
				{
					Args:       []string{"networks", "get", "Cameras", "--output", "json"},
					WantStdout: []string{`"kind": "Network"`, `"name": "Cameras"`, `"vlanId": 50`, `"hostIpAddress": "192.168.50.1"`, `"prefixLength": 24`, `"isolationEnabled": true`},
				},
				{
					Args:       []string{"networks", "set", "Cameras", "--vlan", "51", "--subnet", "192.168.51.254/23", "--unset", "isolationEnabled"},
					WantStdout: []string{`Updated the network "Cameras".`, "vlanId: 50", "51", "ipv4Configuration.hostIpAddress: 192.168.50.1", "192.168.51.254", "ipv4Configuration.prefixLength: 24", "23", "- isolationEnabled: true"},
				},
				{
					Args:       []string{"networks", "describe", "Cameras"},
					WantStdout: []string{"Cameras · Network", "VLAN", "51", "Gateway", "192.168.51.254/23"},
					NotStdout:  []string{"internal API", "isolationEnabled"},
				},
				{Args: []string{"networks", "delete", "Cameras", "--yes"}, WantStdout: []string{`Deleted the network "Cameras".`}},
				{Args: []string{"networks", "get", "Cameras"}, WantCode: support.ExitError, WantStderr: []string{`There is no network "Cameras" on site "Default".`, "unifi networks get"}},
			},
		},
		{
			name: "create refuses a name that exists, with advice",
			steps: []resourcetest.Step{
				{
					Args: []string{"networks", "create", "IoT", "--vlan", "77"}, WantCode: support.ExitError,
					WantStderr: []string{`The network "IoT" already exists on site "Default".`, "unifi networks set IoT"},
				},
				{Args: []string{"networks", "get", "IoT", "--output", "json"}, WantStdout: []string{`"vlanId": 20`}},
			},
		},
		{
			name: "--subnet takes CIDR notation and nothing else",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "create", "Lab", "--vlan", "70", "--subnet", "192.168.70.9/24"}},
				{Args: []string{"networks", "get", "Lab"}, WantStdout: []string{"192.168.70.9/24"}},
				{Args: []string{"networks", "set", "Lab", "--subnet", "192.168.70.0"}, WantCode: support.ExitError, WantStderr: []string{`"192.168.70.0" is not an IPv4 subnet in CIDR notation.`, "--subnet 192.168.20.1/24"}},
				{Args: []string{"networks", "set", "Lab", "--subnet", "fd00::1/64"}, WantCode: support.ExitError, WantStderr: []string{"is not an IPv4 subnet"}},
			},
		},
		{
			name: "create fills what every network needs",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "create", "Lab", "--vlan", "50", "--subnet", "192.168.50.1/24"}},
				{Args: []string{"networks", "get", "Lab"}, WantStdout: []string{"Lab", "50", "Gateway", "192.168.50.1/24", "yes"}},
				{Args: []string{"networks", "get", "Lab", "--output", "json"}, WantStdout: []string{`"management": "GATEWAY"`, `"enabled": true`, `"internetAccessEnabled": true`}},
				{Args: []string{"networks", "create", "Bridge", "--vlan", "51", "--management", "switch", "--enabled=false"}},
				{Args: []string{"networks", "get", "Bridge", "--output", "json"}, WantStdout: []string{`"management": "SWITCH"`, `"enabled": false`}},
				{Args: []string{"networks", "create", "FromFile", "-f", "-"}, Stdin: "vlanId: 52\nmanagement: UNMANAGED\n"},
				{Args: []string{"networks", "get", "FromFile", "--output", "json"}, WantStdout: []string{`"management": "UNMANAGED"`, `"enabled": true`, `"vlanId": 52`}},
			},
		},
		{
			name: "typed flags validate their values",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "create", "Lab", "--vlan", "5000"}, WantCode: support.ExitError, WantStderr: []string{"`--vlan 5000` is out of range.", "from 1 to 4094"}},
				{Args: []string{"networks", "set", "IoT", "--vlan", "0"}, WantCode: support.ExitError, WantStderr: []string{"out of range"}},
				{Args: []string{"networks", "set", "IoT", "--management", "CLOUD"}, WantCode: support.ExitError, WantStderr: []string{"`--management` does not accept \"CLOUD\".", "Use one of: GATEWAY, SWITCH, UNMANAGED."}},
				{Args: []string{"networks", "get", "Lab"}, WantCode: support.ExitError},
				{Args: []string{"networks", "get", "IoT", "--output", "json"}, WantStdout: []string{`"vlanId": 20`, `"management": "GATEWAY"`}},
			},
		},
		{
			name: "values of the wrong type are refused and unknown fields noted",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "set", "IoT", "--set", "vlanId=seventy"}, WantCode: support.ExitError, WantStderr: []string{`The field "vlanId" of the network "IoT" is text, but the controller keeps a number there.`}},
				{Args: []string{"networks", "set", "IoT", "--set", "enabled=7"}, WantCode: support.ExitError, WantStderr: []string{`"enabled"`, "true or false"}},
				{Args: []string{"networks", "create", "Lab", "--set", "vlanId=seventy"}, WantCode: support.ExitError, WantStderr: []string{`The field "vlanId" of the new network "Lab" is text`}},
				{Args: []string{"networks", "set", "IoT", "--set", "noSuchField=1"}, WantCode: support.ExitError, WantStderr: []string{`The network "IoT" has the field "noSuchField", which no object of its kind on this site has.`, "--force"}},
				{Args: []string{"networks", "set", "IoT", "--set", "vlanid=21"}, WantCode: support.ExitError, WantStderr: []string{`Did you mean "vlanId" instead of "vlanid"?`}},
				{Args: []string{"networks", "get", "IoT", "--output", "json"}, WantStdout: []string{`"vlanId": 20`}, NotStdout: []string{"noSuchField"}},
				{Args: []string{"networks", "set", "IoT", "--set", "noSuchField=1", "--force"}, WantStdout: []string{"+ noSuchField: 1"}},
				{Args: []string{"networks", "set", "IoT", "--set", "ipv4Configuration.noSuchNested=1"}, WantStdout: []string{"+ ipv4Configuration.noSuchNested: 1"}, WantStderr: []string{`sets "ipv4Configuration.noSuchNested"`, "sent to the controller anyway"}},
				{Args: []string{"networks", "create", "Lab", "--vlan", "71", "--set", "isolatoinEnabled=true"}, WantCode: support.ExitError, WantStderr: []string{`Did you mean "isolationEnabled" instead of "isolatoinEnabled"?`}},
				{Args: []string{"networks", "create", "Lab", "--vlan", "71", "--set", "mdnsForwardingEnabled=true"}, WantStdout: []string{`Created the network "Lab".`}},
			},
		},
		{
			name: "the default network cannot be deleted",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "delete", "Default", "--yes"}, WantCode: support.ExitError, WantStderr: []string{`The network "Default" cannot be deleted: the controller needs it to exist.`, "unifi networks set Default"}},
				{Args: []string{"networks", "delete", "IoT", "Default", "--yes"}, WantCode: support.ExitError},
				{Args: []string{"networks", "get"}, WantStdout: []string{"Default", "IoT"}},
				{Args: []string{"networks", "set", "Default", "--isolated=true"}, WantStdout: []string{`Updated the network "Default".`}},
			},
		},
		{
			name: "references read as names",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "get", "--output", "wide"}, WantStdout: []string{"ZONE", "Internal", "Hotspot"}},
				{Args: []string{"networks", "describe", "IoT"}, WantStdout: []string{"Firewall zone", "IoT", "DHCP", "lease 12h"}, NotStdout: []string{"zoneId"}},
			},
		},
		{
			name: "-f names a file on create and nothing on get",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "create", "Lab", "-f", "-"}, Stdin: "vlanId: 70\n"},
				{Args: []string{"networks", "create", "Lab2", "--filename", "-"}, Stdin: "vlanId: 71\n"},
				{Args: []string{"networks", "create", "Lab3", "--file", "-"}, Stdin: "vlanId: 72\n"},
				{Args: []string{"networks", "get", "-f", "vlanId>70"}, WantCode: support.ExitError},
				{Args: []string{"networks", "get", "--filter", "vlanId > 70"}, WantStdout: []string{"Lab2", "Lab3"}, NotStdout: []string{"Lab "}},
				{Args: []string{"networks", "set", "--help"}, WantStdout: []string{"unifi networks get <name> --output yaml", "--set-stdin path"}, NotStdout: []string{"describe <name>", "--source", "--type"}},
				{Args: []string{"networks", "create", "--help"}, WantStdout: []string{"-f, --filename file", "turn it off with --enabled=false", "--force", "(1 to 4094)"}, NotStdout: []string{"--file "}},
			},
		},
		{
			name: "an empty list is a list in every structured format",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "get", "--filter", `name == "zzz"`, "--output", "yaml"}, WantStdout: []string{"[]"}},
				{Args: []string{"networks", "get", "--filter", `name == "zzz"`, "--output", "json"}, WantStdout: []string{"[]"}},
			},
		},
		{
			name: "a missing object is not offered for creation when deleting",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "delete", "Lab", "--yes"}, WantCode: support.ExitError, WantStderr: []string{`There is no network "Lab"`, "unifi networks get"}},
				{Args: []string{"networks", "describe", "Lab"}, WantCode: support.ExitError, WantStderr: []string{"unifi networks create Lab"}},
			},
		},
		{
			name: "disabling asks, enabling does not",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "disable", "IoT"}, WantCode: support.ExitError, WantStderr: []string{"needs confirmation", "--yes"}},
				{Args: []string{"networks", "get", "IoT", "--output", "json"}, WantStdout: []string{`"enabled": true`}},
				{Args: []string{"networks", "disable", "IoT", "-y"}, WantStdout: []string{`Disabled the network "IoT".`}},
				{Args: []string{"networks", "disable", "IoT"}, WantStdout: []string{"already disabled"}},
				{Args: []string{"networks", "enable", "IoT"}, WantStdout: []string{`Enabled the network "IoT".`}},
			},
		},
		{
			name: "actions report one shape to programs",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "create", "Lab", "--vlan", "70", "--output", "json"}, WantStdout: []string{`"status": "ok"`, `"action": "create"`, `"kind": "network"`, `"name": "Lab"`, `"id": "`, `"changes": []`, `"message": "Created the network \"Lab\"."`}},
				{Args: []string{"networks", "set", "Lab", "--vlan", "71", "--dry-run", "--output", "json"}, WantStdout: []string{`"status": "ok"`, `"dryRun": true`, `"Would change vlanId from 70 to 71."`}},
				{Args: []string{"networks", "get", "Lab", "--output", "json"}, WantStdout: []string{`"vlanId": 70`}},
				{Args: []string{"networks", "set", "Lab", "--vlan", "71", "--output", "json"}, WantStdout: []string{`"action": "set"`, `"Changed vlanId from 70 to 71."`}},
				{Args: []string{"networks", "set", "Lab", "--vlan", "71", "--output", "json"}, WantStdout: []string{`"status": "unchanged"`}},
				{Args: []string{"networks", "disable", "Lab", "--yes", "--output", "yaml"}, WantStdout: []string{"action: disable", "- Changed enabled from true to false."}},
				{Args: []string{"networks", "delete", "Lab", "--yes", "--output", "json"}, WantStdout: []string{`"action": "delete"`, `"name": "Lab"`}, NotStdout: []string{"[\n"}},
				{Args: []string{"networks", "delete", "IoT", "Guest", "--yes", "--output", "json"}, WantStdout: []string{"[\n", `"name": "IoT"`, `"name": "Guest"`}},
			},
		},
		{
			name: "create needs a name",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "create", "--vlan", "77"}, WantCode: support.ExitError, WantStderr: []string{"The new network has no name.", "unifi networks create <name>"}},
			},
		},
		{
			name: "set reports nothing to change and changes nothing on a dry run",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "set", "IoT", "--vlan", "20"}, WantStdout: []string{`Nothing to change: the network "IoT" already has these values.`}},
				{Args: []string{"networks", "set", "IoT", "--vlan", "21", "--dry-run"}, WantStdout: []string{`Would update the network "IoT" (dry run):`, "vlanId: 20", "21"}},
				{Args: []string{"networks", "get", "IoT", "--output", "json"}, WantStdout: []string{`"vlanId": 20`}},
				{Args: []string{"networks", "set", "IoT"}, WantCode: support.ExitError, WantStderr: []string{"was given nothing to change", "--set path=value"}},
			},
		},
		{
			name: "set reads values as YAML",
			steps: []resourcetest.Step{
				{
					Args:       []string{"networks", "set", "IoT", "--set", "vlanId=21", "--set", "enabled=false", "--set", "management=SWITCH", "--set", "ipv4Configuration.dhcpConfiguration.dnsServers=[192.168.20.1, 9.9.9.9]", "--set", "ipv4Configuration.dhcpConfiguration.ipAddressRange={start: 192.168.20.50, stop: 192.168.20.99}"},
					WantStdout: []string{"vlanId: 20", "enabled: true", "false", "management: GATEWAY", "SWITCH", "dnsServers: [192.168.20.1, 9.9.9.9]", "ipAddressRange.start: 192.168.20.100", "192.168.20.50"},
				},
				{
					Args:       []string{"networks", "get", "IoT", "--output", "json"},
					WantStdout: []string{`"vlanId": 21`, `"enabled": false`, `"management": "SWITCH"`, `"9.9.9.9"`, `"start": "192.168.20.50"`, `"leaseTimeSeconds": 43200`},
				},
			},
		},
		{
			name: "set rejects malformed assignments with advice",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "set", "IoT", "--set", "vlanId"}, WantCode: support.ExitError, WantStderr: []string{`"vlanId" is not a field assignment.`, "--set path=value"}},
				{Args: []string{"networks", "set", "IoT", "--set", "vlanId.inner=1"}, WantCode: support.ExitError, WantStderr: []string{`The field "vlanId" holds a value, not an object`}},
			},
		},
		{
			name: "enable and disable switch the network",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "disable", "IoT", "--yes"}, WantStdout: []string{`Disabled the network "IoT".`, "enabled: true", "false"}},
				{Args: []string{"networks", "disable", "IoT", "--yes"}, WantStdout: []string{`The network "IoT" is already disabled.`}},
				{Args: []string{"networks", "enable", "IoT"}, WantStdout: []string{`Enabled the network "IoT".`}},
			},
		},
		{
			name: "delete asks for confirmation and checks every name first",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "delete", "IoT"}, WantCode: support.ExitError, WantStderr: []string{"needs confirmation", "--yes"}},
				{Args: []string{"networks", "rm", "IoT", "Nope", "--yes"}, WantCode: support.ExitError, WantStderr: []string{`There is no network "Nope"`}},
				{Args: []string{"networks", "get", "IoT"}, WantStdout: []string{"IoT"}},
				{Args: []string{"networks", "delete", "IoT", "Guest", "--yes"}, WantStdout: []string{`Deleted 2 networks: "IoT", "Guest".`}},
				{Args: []string{"networks", "delete"}, WantCode: support.ExitError, WantStderr: []string{"takes at least one argument: <name>"}},
			},
		},
		{
			name: "filters and sorts",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "get", "--filter", "vlanId >= 30"}, WantStdout: []string{"Guest", "Servers", "Management"}, NotStdout: []string{"IoT", "Trusted"}},
				{Args: []string{"networks", "get", "--filter", `isolationEnabled && name contains "io"`}, WantStdout: []string{"IoT"}, NotStdout: []string{"Guest"}},
				{Args: []string{"networks", "get", "--filter", `name == "nothing-matches-this"`}, WantStdout: []string{"No networks found."}},
				{Args: []string{"networks", "get", "--sort", "nope"}, WantCode: support.ExitError, WantStderr: []string{`cannot be sorted by "nope"`, "name, vlan, management"}},
				{Args: []string{"networks", "get", "--filter", "vlanId >"}, WantCode: support.ExitError},
			},
		},
		{
			name: "suggests similar names",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "describe", "Serv"}, WantCode: support.ExitError, WantStderr: []string{`There is no network "Serv"`, `Did you mean "Servers"?`}},
			},
		},
		{
			name: "structural parent rejects unknown verbs",
			steps: []resourcetest.Step{
				{Args: []string{"networks", "bogus"}, WantCode: support.ExitError, WantStderr: []string{`"bogus" is not a command of`}},
				{Args: []string{"networks", "describe"}, WantCode: support.ExitError, WantStderr: []string{"takes one argument: <name>"}},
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

func TestNetworksSortOrder(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args []string
		want []string
	}{
		{name: "by name", args: []string{"networks", "get"}, want: []string{"Default", "Guest", "IoT", "Management", "Servers", "Trusted"}},
		{name: "by column", args: []string{"networks", "get", "--sort", "vlan"}, want: []string{"Default", "Trusted", "IoT", "Guest", "Servers", "Management"}},
		{name: "by field path, reversed", args: []string{"networks", "get", "--sort", "vlanId", "--reverse"}, want: []string{"Management", "Servers", "Guest", "IoT", "Trusted", "Default"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := clitest.New(t).RunCommands(t, build, tc.args...)

			position := 0

			for _, name := range tc.want {
				index := strings.Index(result.Stdout[position:], "\n"+name+" ")
				if index < 0 {
					t.Fatalf("%q is missing or out of order in:\n%s", name, result.Stdout)
				}

				position += index + 1
			}
		})
	}
}

func TestNetworksManifestsRoundTrip(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	listed := env.RunCommands(t, build, "networks", "get", "--output", "yaml")
	if listed.Code != support.ExitOK || strings.Count(listed.Stdout, "kind: Network") != 6 || strings.Count(listed.Stdout, "\n---\n") != 5 {
		t.Fatalf("`networks get --output yaml` did not print six YAML documents:\n%s", listed.Stdout)
	}

	single := env.RunCommands(t, build, "networks", "get", "IoT", "--output", "yaml")
	if !strings.HasPrefix(single.Stdout, "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: Network\nmetadata:\n  name: IoT\n") {
		t.Errorf("`networks get IoT --output yaml` is not a single manifest:\n%s", single.Stdout)
	}

	// A manifest printed by get creates the object again after a delete.
	resourcetest.Run(t, env, build,
		resourcetest.Step{Args: []string{"networks", "delete", "IoT", "--yes"}},
		resourcetest.Step{Args: []string{"networks", "create", "-f", "-"}, Stdin: single.Stdout, WantStdout: []string{`Created the network "IoT".`}},
		resourcetest.Step{Args: []string{"networks", "get", "IoT", "--output", "json"}, WantStdout: []string{`"vlanId": 20`, `"domainName": "iot.home.arpa"`}},
		resourcetest.Step{Args: []string{"networks", "create", "Copy", "-f", "-", "--vlan", "66"}, Stdin: single.Stdout, WantStdout: []string{`Created the network "Copy".`}},
		resourcetest.Step{Args: []string{"networks", "get", "Copy", "--output", "json"}, WantStdout: []string{`"vlanId": 66`, `"domainName": "iot.home.arpa"`}},
	)
}

func TestNetworksCreateFromSpecFile(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		stdin      string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name: "bare spec", stdin: "vlanId: 70\nmanagement: GATEWAY\n",
			args: []string{"networks", "create", "Lab", "-f", "-"}, wantStdout: `Created the network "Lab".`,
		},
		{
			name: "bare spec without a name", stdin: "vlanId: 70\n",
			args: []string{"networks", "create", "-f", "-"}, wantCode: support.ExitError, wantStderr: "The new network has no name.",
		},
		{
			name:  "manifest of another kind",
			stdin: "apiVersion: network.unifi.specht-labs.de/v1alpha1\nkind: WifiBroadcast\nmetadata:\n  name: X\nspec: {}\n",
			args:  []string{"networks", "create", "-f", "-"}, wantCode: support.ExitError, wantStderr: "holds a WifiBroadcast",
		},
		{
			name: "broken YAML", stdin: "vlanId: [70\n",
			args: []string{"networks", "create", "Lab", "-f", "-"}, wantCode: support.ExitError, wantStderr: "Standard input is not valid YAML.",
		},
		{
			name: "missing file",
			args: []string{"networks", "create", "Lab", "-f", "/nonexistent/spec.yaml"}, wantCode: support.ExitError, wantStderr: `The file "/nonexistent/spec.yaml" cannot be read.`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			env.Stdin = tc.stdin

			result := env.RunCommands(t, build, tc.args...)
			if result.Code != tc.wantCode || !strings.Contains(result.Stdout, tc.wantStdout) || !strings.Contains(result.Stderr, tc.wantStderr) {
				t.Errorf("exit code %d, want %d\nstdout: %s\nstderr: %s", result.Code, tc.wantCode, result.Stdout, result.Stderr)
			}
		})
	}
}
