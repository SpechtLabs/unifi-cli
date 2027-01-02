package buckle_test

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/buckle"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// run executes `unifi buckle <args>`.
func run(t *testing.T, args ...string) clitest.Result {
	t.Helper()

	return clitest.New(t).RunCommands(t, func(application *app.App) []*cobra.Command {
		return []*cobra.Command{buckle.NewCommand(buckle.WithApp(application))}
	}, append([]string{"buckle"}, args...)...)
}

func TestServeRefuses(t *testing.T) {
	cases := []struct {
		name   string
		server string
		args   []string
		says   string
	}{
		{name: "without a server", server: "", args: []string{"serve"}, says: "BUCKLE_SERVER"},
		{name: "with arguments", server: "http://127.0.0.1:1", args: []string{"serve", "extra"}, says: "extra"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("BUCKLE_SERVER", tc.server)

			result := run(t, tc.args...)
			if result.Code == 0 || !strings.Contains(result.Stderr, tc.says) {
				t.Errorf("serve exited with %d and said %q, and should fail naming %q", result.Code, result.Stderr, tc.says)
			}
		})
	}
}
