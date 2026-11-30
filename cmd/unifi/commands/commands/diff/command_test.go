package diff_test

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/diff"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/export"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/networks"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

const header = "apiVersion: network.unifi.specht-labs.de/v1alpha1\n"

// The manifests the scenarios compare.
const (
	cameras = header + "kind: Network\nmetadata:\n  name: Cameras\nspec:\n  vlanId: 50\n  ipv4Configuration:\n    subnet: 192.168.50.0/24\n"
	iot     = header + "kind: Network\nmetadata:\n  name: IoT\nspec:\n  vlanId: 21\n"
	guest   = header + "kind: Network\nmetadata:\n  name: Guest\nspec:\n  vlanId: 30\n"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{
		diff.NewCommand(diff.WithApp(application)),
		export.NewCommand(export.WithApp(application)),
		networks.NewCommand(networks.WithApp(application)),
	}
}

func TestDiff(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "exits with 0 when the site matches",
			steps: []resourcetest.Step{
				{Args: []string{"diff", "-f", "-"}, Stdin: guest, WantStdout: []string{"No differences: 1 object in sync."}, NotStdout: []string{"Site Default", "unchanged"}},
				{Args: []string{"diff", "-f", "-", "--output", "wide"}, Stdin: guest, WantStdout: []string{`unchanged  Network "Guest"`}},
			},
		},
		{
			name: "exits with 2 and shows every difference",
			steps: []resourcetest.Step{
				{
					Args: []string{"diff", "-f", "-"}, Stdin: cameras + "---\n" + iot + "---\n" + guest, WantCode: support.ExitChanges,
					WantStdout: []string{
						`+ create  Network "Cameras"`, "+ ipv4Configuration.subnet: 192.168.50.0/24", "+ vlanId: 50",
						`~ update  Network "IoT"`, "~ vlanId: 20", "21", "1 to create, 1 to update, 1 unchanged",
					},
					NotStdout: []string{`"Guest"`, "delete"},
				},
				{Args: []string{"networks", "get", "IoT", "--output", "json"}, WantStdout: []string{`"vlanId": 20`}},
				{Args: []string{"networks", "get", "Cameras"}, WantCode: support.ExitError},
			},
		},
		{
			name: "prune shows what would be deleted",
			steps: []resourcetest.Step{
				{
					Args: []string{"diff", "-f", "-", "--prune"}, Stdin: guest, WantCode: support.ExitChanges,
					WantStdout: []string{`- delete  Network "IoT"`, `- delete  Network "Trusted"`, "4 to delete, 1 unchanged"},
				},
			},
		},
		{
			name: "structured output keeps the exit code",
			steps: []resourcetest.Step{
				{
					Args: []string{"diff", "-f", "-", "--output", "json"}, Stdin: iot, WantCode: support.ExitChanges,
					WantStdout: []string{`"action": "update"`, `"kind": "Network"`, `"path": "vlanId"`, `"old": 20`, `"new": 21`},
				},
				{Args: []string{"diff", "-f", "-", "--output", "json"}, Stdin: guest, WantStdout: []string{`"action": "unchanged"`}},
			},
		},
		{
			name: "a manifest is never silently ignored",
			steps: []resourcetest.Step{
				{
					Args: []string{"diff", "-f", "-"}, Stdin: strings.Replace(iot, "kind: Network", "kind: networks", 1), WantCode: support.ExitError,
					WantStderr: []string{`has the kind "networks", which is not how manifests name a kind.`, "Did you mean `kind: Network`?"},
				},
				{Args: []string{"diff", "-f", "-"}, Stdin: strings.Replace(iot, "kind: Network", "kind: wifi", 1), WantCode: support.ExitError, WantStderr: []string{"Did you mean `kind: WifiBroadcast`?"}},
				{Args: []string{"diff", "-f", "-"}, Stdin: strings.Replace(iot, "kind: Network", "kind: network", 1), WantCode: support.ExitChanges, WantStdout: []string{`~ update  Network "IoT"`}},
				{Args: []string{"diff", "-f", "-"}, Stdin: "metadata:\n  name: IoT\n", WantCode: support.ExitError, WantStderr: []string{"Document 1 of standard input"}},
			},
		},
		{
			name: "fields no object has are refused unless forced",
			steps: []resourcetest.Step{
				{Args: []string{"diff", "-f", "-"}, Stdin: strings.Replace(iot, "vlanId: 21", "vlanID: 21", 1), WantCode: support.ExitError, WantStderr: []string{`The network "IoT" has the field "vlanID"`, `Did you mean "vlanId" instead of "vlanID"?`, "--force"}},
				{Args: []string{"diff", "-f", "-", "--force"}, Stdin: strings.Replace(iot, "vlanId: 21", "vlanID: 21", 1), WantCode: support.ExitChanges, WantStdout: []string{"+ vlanID: 21"}},
				{
					Args: []string{"diff", "-f", "-"}, Stdin: iot + "  ipv4Configuration:\n    prefixLenght: 24\n", WantCode: support.ExitChanges,
					WantStderr: []string{`sets "ipv4Configuration.prefixLenght"`}, WantStdout: []string{"ipv4Configuration.prefixLenght"},
				},
			},
		},
		{
			name: "exits with 1 when the comparison fails",
			steps: []resourcetest.Step{
				{Args: []string{"diff", "-f", "-"}, Stdin: "kind: [\n", WantCode: support.ExitError, WantStderr: []string{"is not valid YAML"}},
				{Args: []string{"diff"}, WantCode: support.ExitError, WantStderr: []string{"No manifests were given."}},
				{Args: []string{"diff", "-f", "-", "--site", "Nowhere"}, Stdin: guest, WantCode: support.ExitError},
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

func TestDiffOfExportIsEmpty(t *testing.T) {
	t.Parallel()

	env := clitest.New(t)

	exported := env.RunCommands(t, build, "export", "--all-sites")
	if exported.Code != support.ExitOK {
		t.Fatalf("export failed: %s", exported.Stderr)
	}

	env.Stdin = exported.Stdout

	result := env.RunCommands(t, build, "diff", "-f", "-")
	if result.Code != support.ExitOK || !strings.Contains(result.Stdout, "No differences") {
		t.Errorf("the diff of an export is not empty (exit code %d):\n%s\n%s", result.Code, result.Stdout, result.Stderr)
	}

	// Another site differs from the export of this one.
	single := env.RunCommands(t, build, "export", "networks")
	env.Stdin = single.Stdout

	// Its networks reference this site's firewall zones by ID, which the
	// other site does not have: that is refused, not planned.
	other := env.RunCommands(t, build, "diff", "-f", "-", "--site", "Lake House")
	if other.Code != support.ExitError || !strings.Contains(other.Stderr, "not portable across") || !strings.Contains(other.Stderr, `"zoneId"`) {
		t.Errorf("comparing one site's export with another site exited with %d:\n%s", other.Code, other.Stderr)
	}
}
