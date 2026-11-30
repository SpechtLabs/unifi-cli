package routes_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/routes"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{routes.NewCommand(routes.WithApp(application))}
}

func TestRoutes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "creates a next-hop route from flags",
			steps: []resourcetest.Step{
				{Args: []string{"routes", "get"}, WantStdout: []string{"DESTINATION", "NEXT HOP", "Lab behind Proxmox", "10.99.0.0/24"}},
				{Args: []string{"routes", "create", "Workshop", "--destination", "10.50.0.0/24", "--next-hop", "192.168.40.12", "--distance", "5", "--enabled=true"}, WantStdout: []string{`Created the static route "Workshop".`}},
				{Args: []string{"routes", "get", "Workshop", "--output", "json"}, WantStdout: []string{`"static-route_network": "10.50.0.0/24"`, `"static-route_type": "nexthop-route"`, `"type": "static-route"`, `"static-route_distance": 5`}},
				{Args: []string{"static-routes", "disable", "Workshop", "--yes"}, WantStdout: []string{`Disabled the static route "Workshop".`}},
				{Args: []string{"routes", "set", "Workshop", "--unset", "static-route_distance"}, WantStdout: []string{"~ static-route_distance: 5 → 0"}},
				{Args: []string{"routes", "get", "Workshop", "--output", "json"}, WantStdout: []string{`"static-route_distance": 0`}},
				{Args: []string{"routes", "set", "Workshop", "--unset", "static-route_distance"}, WantStdout: []string{"Nothing to change"}},
				{Args: []string{"routes", "set", "Workshop", "--set", "distance=5"}, WantCode: support.ExitError, WantStderr: []string{`Did you mean "static-route_distance" instead of "distance"?`}},
				{Args: []string{"routes", "set", "--help"}, WantStdout: []string{"clear a field by its path"}},
				// The typed flags vouch for their fields: no route here has an
				// interface yet, and `--set` of a flag's field is not a typo.
				{Args: []string{"routes", "set", "Workshop", "--set", "static-route_type=interface-route"}, WantStdout: []string{"static-route_type"}},
				{Args: []string{"route", "rm", "Workshop", "--yes"}, WantStdout: []string{`Deleted the static route "Workshop".`}},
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
