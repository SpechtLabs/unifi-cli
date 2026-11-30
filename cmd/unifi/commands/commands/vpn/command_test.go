package vpn_test

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands/commands/vpn"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd/resourcetest"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/testing/clitest"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

func build(application *app.App) []*cobra.Command {
	return []*cobra.Command{vpn.NewCommand(vpn.WithApp(application))}
}

func TestVPN(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		steps []resourcetest.Step
	}{
		{
			name: "servers, clients and site-to-site tunnels share one collection but not their lists",
			steps: []resourcetest.Step{
				{Args: []string{"vpn", "servers", "get"}, WantStdout: []string{"WireGuard", "WireGuard server", "51820", "OpenVPN Legacy"}, NotStdout: []string{"Privacy VPN", "Lake House", "Nordlicht Fiber"}},
				{Args: []string{"vpn", "clients", "get"}, WantStdout: []string{"Privacy VPN", "WireGuard client"}, NotStdout: []string{"WireGuard  "}},
				{Args: []string{"vpn", "site-to-site", "get"}, WantStdout: []string{"Lake House", "IPsec", "198.51.100.23"}},
				{Args: []string{"vpn", "s2s", "describe", "Lake House"}, WantStdout: []string{"SiteToSiteVPN", "internal API", "ipsec_peer_ip", "remote_vpn_subnets", "192.168.50.0/24"}},
			},
		},
		{
			name: "a created server is a server",
			steps: []resourcetest.Step{
				{Args: []string{"vpn", "servers", "create", "Road Warriors", "--type", "wireguard-server", "--subnet", "192.168.62.1/24", "--port", "51822"}, WantStdout: []string{`Created the VPN server "Road Warriors".`}},
				{Args: []string{"vpn", "servers", "get", "Road Warriors", "--output", "json"}, WantStdout: []string{`"purpose": "remote-user-vpn"`, `"local_port": 51822`}},
				{Args: []string{"vpn", "clients", "get", "Road Warriors"}, WantCode: support.ExitError},
				{Args: []string{"vpn", "servers", "disable", "Road Warriors", "--yes"}, WantStdout: []string{`Disabled the VPN server "Road Warriors".`}},
				{Args: []string{"vpn", "servers", "delete", "Road Warriors", "--yes"}},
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
