package vouchers_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/vouchers"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{vouchers.NewCommand(vouchers.WithApp(application))}
}

func TestVouchers(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "shows the code the controller generated",
			steps: []resourcetest.Step{
				{Args: []string{"vouchers", "get"}, WantStdout: []string{"NAME", "CODE", "MINUTES", "GUESTS", "EXPIRED", "Babysitter", "7720316495", "480"}},
				{Args: []string{"vouchers", "create", "Plumber", "--minutes", "120", "--guests", "2"}, WantStdout: []string{`Created the voucher "Plumber".`}},
				{Args: []string{"vouchers", "get", "Plumber", "--output", "yaml"}, WantStdout: []string{"kind: Voucher", "timeLimitMinutes: 120", "authorizedGuestLimit: 2", "status:", "code: "}},
				{Args: []string{"vouchers", "describe", "Plumber"}, WantStdout: []string{"Voucher", "timeLimitMinutes", "Status", "code", "createdAt"}},
				{Args: []string{"vouchers", "get", "--filter", "expired=true"}, WantStdout: []string{"Craftsman"}, NotStdout: []string{"Babysitter", "Plumber"}},
				{Args: []string{"voucher", "delete", "Plumber", "--yes"}, WantStdout: []string{`Deleted the voucher "Plumber".`}},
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
