package rules

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{"enabled": true}),
		resourcecmd.WithNameHeader("Description"),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Kids bedtime", Create: "--action BLOCK --matching INTERNET", Set: "--enabled=true", Filter: `action == "BLOCK"`}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "action", Path: "action", Usage: "what happens to matching traffic", Enum: []string{"BLOCK", "ALLOW"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "matching", Path: "matching_target", Usage: "what the rule matches on", Values: []string{"INTERNET", "APP", "APP_CATEGORY", "DOMAIN", "IP", "REGION", "LOCAL_NETWORK"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "enabled", Path: "enabled", Type: resourcecmd.Bool, Usage: "whether the rule is active"}),
		resourcecmd.WithEnable("enabled"),
	}
}
