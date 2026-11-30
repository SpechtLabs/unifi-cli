package policies

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{"enabled": true, "loggingEnabled": false}),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Block IoT to Internal", Create: "--action BLOCK --source IoT --destination Internal", Set: "--logging=true", Filter: `action.type == "BLOCK"`}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "action", Path: "action.type", Usage: "what happens to matching traffic", Enum: []string{"ALLOW", "BLOCK", "REJECT"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "source", Path: "source.zoneId", Usage: "zone the traffic comes from, by name", Reference: resource.KindFirewallZone}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "destination", Path: "destination.zoneId", Usage: "zone the traffic goes to, by name", Reference: resource.KindFirewallZone}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "description", Path: "description", Usage: "free-text description"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "logging", Path: "loggingEnabled", Type: resourcecmd.Bool, Usage: "whether matches are logged"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "enabled", Path: "enabled", Type: resourcecmd.Bool, Usage: "whether the policy is active"}),
		resourcecmd.WithEnable("enabled"),
	}
}
