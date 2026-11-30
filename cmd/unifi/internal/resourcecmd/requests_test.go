package resourcecmd_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// kinds builds the subjects of several kinds, each named after its kind's
// command.
func kinds(names ...string) clitest.Build {
	return func(application *app.App) []*cobra.Command {
		commands := make([]*cobra.Command, 0, len(names))

		for _, name := range names {
			descriptor, _ := resource.Builtin().Lookup(name)

			cmd := support.Structural(&cobra.Command{Use: strings.ReplaceAll(descriptor.Command, " ", "-")})
			cmd.AddCommand(resourcecmd.Verbs(application, descriptor, resourcecmd.WithEnable("enabled"))...)
			commands = append(commands, cmd)
		}

		return commands
	}
}

// resourceRequests counts the requests for configuration objects the mock
// controller received: lists (with their pages) and single items apart.
func resourceRequests(env *clitest.Env) (lists, items int) {
	item := regexp.MustCompile(`/sites/[^/]+/.+/[0-9a-f]{8}-[0-9a-f-]{27}($|\?)`)

	for request, count := range env.Controller.Requests() {
		switch {
		case !strings.Contains(request, "/integration/v1/sites/"):
		case item.MatchString(request):
			items += count
		default:
			lists += count
		}
	}

	return lists, items
}

// TestRequestsPerVerb pins what a verb costs against the official API, where
// a list returns summaries and every full object is one more request. The
// default table must not pay per object when the summaries hold its columns.
func TestRequestsPerVerb(t *testing.T) {
	t.Parallel()

	const policies = 13 // firewall policies in the fixture

	cases := []struct {
		name      string
		args      []string
		wantLists int
		wantItems int
	}{
		// The policies and, for the zone names, the zones: two lists.
		{name: "table from summaries", args: []string{"firewall-policies", "get"}, wantLists: 2, wantItems: 0},
		{name: "filtered and sorted by summary fields", args: []string{"firewall-policies", "get", "--filter", "enabled=true", "--sort", "action"}, wantLists: 2, wantItems: 0},
		{name: "one object by name", args: []string{"firewall-policies", "get", "Block IoT to Internal"}, wantLists: 2, wantItems: 0},
		{name: "zones need no second kind's objects", args: []string{"firewall-zones", "get"}, wantLists: 2, wantItems: 0},
		{name: "wifi table", args: []string{"wifi", "get"}, wantLists: 2, wantItems: 0},
		{name: "delete resolves names from summaries", args: []string{"firewall-policies", "delete", "Block IoT to Internal", "--yes"}, wantLists: 1, wantItems: 1},
		// One object in full is the list plus one item, however many
		// objects the kind has.
		{name: "describe", args: []string{"firewall-policies", "describe", "Block IoT to Internal"}, wantLists: 2, wantItems: 1},
		{name: "set", args: []string{"firewall-policies", "set", "Block IoT to Internal", "--set", "loggingEnabled=false", "--dry-run"}, wantLists: 1, wantItems: 1},
		{name: "enable", args: []string{"firewall-policies", "enable", "Block IoT to Internal"}, wantLists: 1, wantItems: 1},
		// What the summaries lack falls back to the full objects. The
		// client answers the second listing of a kind from the first, so
		// the fallback costs the items but no further list request.
		{name: "a filter on a detail field", args: []string{"firewall-policies", "get", "--filter", "loggingEnabled=true"}, wantLists: 2, wantItems: policies},
		{name: "free text", args: []string{"firewall-policies", "get", "--filter", "cameras"}, wantLists: 2, wantItems: policies},
		{name: "wide", args: []string{"firewall-policies", "get", "--output", "wide"}, wantLists: 2, wantItems: policies},
		{name: "yaml", args: []string{"firewall-policies", "get", "--output", "yaml"}, wantLists: 1, wantItems: policies},
		{name: "a column only the detail has", args: []string{"networks", "get"}, wantLists: 1, wantItems: 6},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env := clitest.New(t)
			env.Controller.ResetRequests()

			result := env.RunCommands(t, kinds("FirewallPolicy", "FirewallZone", "WifiBroadcast", "Network"), tc.args...)
			if result.Code != support.ExitOK {
				t.Fatalf("exit code %d: %s", result.Code, result.Stderr)
			}

			lists, items := resourceRequests(env)
			if lists != tc.wantLists || items != tc.wantItems {
				t.Errorf("`unifi %s` cost %d list and %d item requests, want %d and %d:\n%v",
					strings.Join(tc.args, " "), lists, items, tc.wantLists, tc.wantItems, env.Controller.Requests())
			}
		})
	}
}
