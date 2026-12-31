package qos

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{"enabled": true}),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Prioritize video calls", Create: "--filename qos.yaml", Set: "--enabled=false", Filter: `objective == "PRIORITIZE"`}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "objective", Path: "objective", Usage: "what happens to matching traffic", Values: []string{"PRIORITIZE", "LIMIT", "PRIORITIZE_AND_LIMIT"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "enabled", Path: "enabled", Type: resourcecmd.Bool, Usage: "whether the rule is active"}),
		resourcecmd.WithEnable("enabled"),
	}
}
