package portforwards

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{"enabled": true, "src": "any", "pfwd_interface": "wan", "log": false}),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Minecraft", Create: "--protocol tcp_udp --port 25565 --to 192.168.40.30 --to-port 25565", Set: "--to 192.168.40.31", Filter: "enabled=false"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "protocol", Path: "proto", Usage: "protocol to forward", Enum: []string{"tcp", "udp", "tcp_udp"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "port", Path: "dst_port", Usage: "WAN port or port range"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "to", Path: "fwd", Usage: "address of the device that receives the traffic"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "to-port", Path: "fwd_port", Usage: "port on the receiving device"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "source", Path: "src", Usage: "allowed source address, or any"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "enabled", Path: "enabled", Type: resourcecmd.Bool, Usage: "whether the rule is active"}),
		resourcecmd.WithEnable("enabled"),
	}
}
