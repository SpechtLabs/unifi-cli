package routes

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{"enabled": true}),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Lab behind Proxmox", Create: "--destination 10.99.0.0/24 --next-hop 192.168.40.11", Set: "--distance 5"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "destination", Path: "static-route_network", Usage: "destination subnet in CIDR notation", Implies: map[string]any{"type": "static-route"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "next-hop", Path: "static-route_nexthop", Usage: "address of the router that reaches the destination", Implies: map[string]any{"static-route_type": "nexthop-route"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "distance", Path: "static-route_distance", Type: resourcecmd.Int, Range: resourcecmd.Between(1, 255), Usage: "administrative distance; lower wins"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "enabled", Path: "enabled", Type: resourcecmd.Bool, Usage: "whether the route is installed"}),
		resourcecmd.WithEnable("enabled"),
	}
}
