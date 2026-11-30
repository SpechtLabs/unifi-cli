package groups

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Cameras", Create: "--type address-group --members 192.168.20.31,192.168.20.32", Set: "--members 192.168.20.31", Filter: `group_type == "port-group"`}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "type", Path: "group_type", Usage: "what the group holds", Enum: []string{"address-group", "ipv6-address-group", "port-group"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "members", Path: "group_members", Type: resourcecmd.StringList, Usage: "addresses, subnets or ports in the group"}),
	}
}
