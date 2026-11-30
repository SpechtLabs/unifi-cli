package dns_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/dns"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{dns.NewCommand(dns.WithApp(application))}
}

func TestDNS(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "objects are named by their domain and show their value whatever the type",
			steps: []resourcetest.Step{
				{Args: []string{"dns", "get"}, WantStdout: []string{"DOMAIN", "VALUE", "nas.home.arpa", "192.168.40.10", "photos.home.arpa", "CNAME", "lake.home.arpa", "192.168.50.1"}},
			},
		},
		{
			name: "--value sets the field that fits the type",
			steps: []resourcetest.Step{
				{Args: []string{"dns", "create", "tv.home.arpa", "--type", "A_RECORD", "--value", "192.168.20.50", "--ttl", "300"}, WantStdout: []string{`Created the DNS policy "tv.home.arpa".`}},
				{Args: []string{"dns", "get", "tv.home.arpa", "--output", "json"}, WantStdout: []string{`"ipv4Address": "192.168.20.50"`, `"ttlSeconds": 300`}},
				{Args: []string{"dns", "create", "media.home.arpa", "--type", "CNAME_RECORD", "--value", "nas.home.arpa"}},
				{Args: []string{"dns", "get", "media.home.arpa", "--output", "json"}, WantStdout: []string{`"targetDomain": "nas.home.arpa"`}, NotStdout: []string{"ipv4Address"}},
				{Args: []string{"dns", "create", "corp.example", "--type", "FORWARD_DOMAIN", "--value", "10.0.0.53"}},
				{Args: []string{"dns", "get", "corp.example", "--output", "json"}, WantStdout: []string{`"ipAddress": "10.0.0.53"`}},
				{Args: []string{"dns", "set", "photos.home.arpa", "--value", "pve1.home.arpa"}, WantStdout: []string{"targetDomain: nas.home.arpa", "pve1.home.arpa"}},
				{Args: []string{"dns", "disable", "tv.home.arpa", "--yes"}, WantStdout: []string{`Disabled the DNS policy "tv.home.arpa".`}},
				{Args: []string{"dns-policies", "delete", "tv.home.arpa", "media.home.arpa", "--yes"}, WantStdout: []string{"Deleted 2 DNS policies"}},
			},
		},
		{
			name: "names the argument after the domain",
			steps: []resourcetest.Step{
				{Args: []string{"dns", "describe"}, WantCode: support.ExitError, WantStderr: []string{"<domain>"}},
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
