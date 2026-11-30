package sitetosite

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{"enabled": true}),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Lake House", Create: "--type ipsec-vpn --peer 198.51.100.23", Set: "--peer 198.51.100.24"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "type", Path: "vpn_type", Usage: "VPN protocol", Values: []string{"ipsec-vpn", "openvpn-vpn"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "peer", Path: "ipsec_peer_ip", Usage: "public address of the remote site"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "enabled", Path: "enabled", Type: resourcecmd.Bool, Usage: "whether the tunnel is up"}),
		resourcecmd.WithEnable("enabled"),
	}
}
