package internet

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "LTE Backup", Create: "--type dhcp", Set: "--dns 9.9.9.9", Filter: `wan_type == "pppoe"`}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "type", Path: "wan_type", Usage: "how the connection gets its address", Values: []string{"dhcp", "static", "pppoe"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "dns", Path: "wan_dns1", Usage: "primary DNS server"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "dns2", Path: "wan_dns2", Usage: "secondary DNS server"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "load-balance", Path: "wan_load_balance_type", Usage: "role among several connections", Values: []string{"failover-only", "weighted"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "enabled", Path: "enabled", Type: resourcecmd.Bool, Usage: "whether the connection is used"}),
	}
}
