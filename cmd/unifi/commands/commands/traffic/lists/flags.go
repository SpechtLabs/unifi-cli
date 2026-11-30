package lists

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{"items": []any{}}),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Web Ports", Create: "--type PORTS --set 'items=[{type: PORT_NUMBER, value: 443}]'", Set: "--set 'items=[{type: PORT_NUMBER, value: 8443}]'", Filter: `type == "PORTS"`}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "type", Path: "type", Usage: "what the list holds", Enum: []string{"PORTS", "IPV4_ADDRESSES", "IPV6_ADDRESSES"}}),
	}
}
