package acls_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/acls"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{acls.NewCommand(acls.WithApp(application))}
}

func TestACLs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "lists, switches and changes rules",
			steps: []resourcetest.Step{
				{Args: []string{"acls", "get"}, WantStdout: []string{"NAME", "TYPE", "ACTION", "ENABLED", "Isolate cameras", "IPv4", "Block"}},
				{Args: []string{"acls", "enable", "Block unknown lab MAC"}, WantStdout: []string{`Enabled the ACL rule "Block unknown lab MAC".`}},
				{Args: []string{"acl", "set", "Isolate cameras", "--action", "ALLOW", "--description", "Temporarily open"}, WantStdout: []string{"action: BLOCK", "ALLOW", "description:"}},
				{Args: []string{"acls", "create", "Lab", "--type", "MAC", "--action", "BLOCK"}, WantStdout: []string{`Created the ACL rule "Lab".`}},
				{Args: []string{"acls", "delete", "Lab", "--yes"}},
				{Args: []string{"acls", "describe", "Lab"}, WantCode: support.ExitError, WantStderr: []string{`There is no ACL rule "Lab"`}},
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
