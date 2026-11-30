package zones

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{"networkIds": []any{}}),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "IoT", Create: "--networks IoT,Cameras", Set: "--networks IoT"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "networks", Path: "networkIds", Type: resourcecmd.StringList, Usage: "networks that belong to the zone, by name", Reference: resource.KindNetwork}),
	}
}
