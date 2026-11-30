package acls

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{"enabled": true}),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Isolate cameras", Create: "--type IPV4 --action BLOCK", Set: "--action ALLOW", Filter: `action == "BLOCK"`}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "type", Path: "type", Usage: "what the rule matches on", Enum: []string{"IPV4", "MAC"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "action", Path: "action", Usage: "what happens to matching traffic", Enum: []string{"ALLOW", "BLOCK"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "description", Path: "description", Usage: "free-text description"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "enabled", Path: "enabled", Type: resourcecmd.Bool, Usage: "whether the rule is active"}),
		resourcecmd.WithEnable("enabled"),
	}
}
