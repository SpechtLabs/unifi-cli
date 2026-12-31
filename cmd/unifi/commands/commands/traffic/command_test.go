package traffic_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/traffic"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{traffic.NewCommand(traffic.WithApp(application))}
}

func TestTraffic(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "round trip on the internal v2 API: create, read, update, delete",
			steps: []resourcetest.Step{
				{Args: []string{"traffic", "rules", "get"}, WantStdout: []string{"DESCRIPTION", "ACTION", "MATCHING", "Kids bedtime"}},
				{Args: []string{"traffic", "rules", "create", "Block games at night", "--action", "BLOCK", "--matching", "INTERNET", "--enabled=true", "--set", "schedule={mode: ALWAYS}"}, WantStdout: []string{`Created the traffic rule "Block games at night".`}},
				{Args: []string{"traffic", "rules", "get", "Block games at night", "--output", "json"}, WantStdout: []string{`"kind": "TrafficRule"`, `"action": "BLOCK"`, `"matching_target": "INTERNET"`, `"mode": "ALWAYS"`}},
				{Args: []string{"traffic", "rules", "disable", "Block games at night", "--yes"}, WantStdout: []string{`Disabled the traffic rule "Block games at night".`}},
				{Args: []string{"traffic", "rules", "set", "Block games at night", "--action", "ALLOW"}, WantStdout: []string{"action: BLOCK", "ALLOW"}},
				{Args: []string{"traffic", "rules", "get", "--filter", "!enabled"}, WantStdout: []string{"Block games at night", "Kids bedtime"}, NotStdout: []string{"Limit guest bandwidth"}},
				{Args: []string{"traffic", "rules", "delete", "Block games at night", "--yes"}, WantStdout: []string{`Deleted the traffic rule "Block games at night".`}},
				{Args: []string{"traffic", "rules", "get"}, NotStdout: []string{"Block games at night"}},
			},
		},
		{
			name: "routes and lists are separate subjects",
			steps: []resourcetest.Step{
				{Args: []string{"traffic", "routes", "get"}, WantStdout: []string{"Streaming via Privacy VPN", "Domain", "INTERFACE", "Privacy VPN  ", "Nordlicht Fiber"}},
				{Args: []string{"traffic", "lists", "get"}, WantStdout: []string{"Web Ports", "Ports", "80, 443, 8080-8090"}},
				{Args: []string{"traffic", "lists", "set", "Web Ports", "--set", "items=[{type: PORT_NUMBER, value: 8443}]"}, WantStdout: []string{`Updated the traffic matching list "Web Ports".`}},
				{Args: []string{"traffic", "lists", "get", "Web Ports"}, WantStdout: []string{"8443"}, NotStdout: []string{"8080-8090"}},
			},
		},
		{
			name: "QoS rules round trip",
			steps: []resourcetest.Step{
				{Args: []string{"traffic", "qos", "get"}, WantStdout: []string{"OBJECTIVE", "Prioritize video calls", "App category"}},
				{Args: []string{"traffic", "qos", "create", "Limit backups", "--objective", "LIMIT", "--set", "download_limit_kbps=50000", "--force"}, WantStdout: []string{`Created the QoS rule "Limit backups".`}},
				{Args: []string{"traffic", "qos", "disable", "Limit backups", "--yes"}, WantStdout: []string{`Disabled the QoS rule "Limit backups".`}},
				{Args: []string{"traffic", "qos", "get", "Limit backups", "--output", "json"}, WantStdout: []string{`"kind": "QoSRule"`, `"objective": "LIMIT"`, `"enabled": false`}},
				{Args: []string{"traffic", "qos", "delete", "Limit backups", "--yes"}, WantStdout: []string{`Deleted the QoS rule "Limit backups".`}},
			},
		},
		{
			name: "the parent only groups",
			steps: []resourcetest.Step{
				{Args: []string{"traffic", "get"}, WantCode: support.ExitError, WantStderr: []string{`"get" is not a command of`}},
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
