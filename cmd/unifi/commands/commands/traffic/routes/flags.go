package routes

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{"enabled": true}),
		resourcecmd.WithNameHeader("Description"),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Streaming via Privacy VPN", Create: "--matching DOMAIN", Set: "--kill-switch=true", Filter: `matching_target == "DOMAIN"`}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "matching", Path: "matching_target", Usage: "what the route matches on", Values: []string{"INTERNET", "DOMAIN", "IP", "REGION"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "kill-switch", Path: "kill_switch_enabled", Type: resourcecmd.Bool, Usage: "whether traffic is dropped when the tunnel is down"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "enabled", Path: "enabled", Type: resourcecmd.Bool, Usage: "whether the route is active"}),
		resourcecmd.WithEnable("enabled"),
	}
}
