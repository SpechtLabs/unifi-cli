package servers

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{"enabled": true}),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "WireGuard", Create: "--type wireguard-server --subnet 192.168.60.1/24 --port 51820", Set: "--port 51821", Filter: `vpn_type == "wireguard-server"`}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "type", Path: "vpn_type", Usage: "VPN protocol", Values: []string{"wireguard-server", "openvpn-server", "l2tp-server"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "subnet", Path: "ip_subnet", Usage: "gateway address and prefix of the client subnet, such as 192.168.60.1/24"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "port", Path: "local_port", Type: resourcecmd.Int, Range: resourcecmd.Between(1, 65535), Usage: "port the server listens on"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "enabled", Path: "enabled", Type: resourcecmd.Bool, Usage: "whether the server is running"}),
		resourcecmd.WithEnable("enabled"),
	}
}
