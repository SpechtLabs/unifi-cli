package clients

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{"enabled": true}),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Privacy VPN", Create: "--type wireguard-client", Set: "--enabled=false"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "type", Path: "vpn_type", Usage: "VPN protocol", Values: []string{"wireguard-client", "openvpn-client"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "enabled", Path: "enabled", Type: resourcecmd.Bool, Usage: "whether the tunnel is up"}),
		resourcecmd.WithEnable("enabled"),
	}
}
