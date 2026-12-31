package contentfilters

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// fieldEnabled is the switch of a content filter.
const fieldEnabled = "enabled"

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{
			fieldEnabled: true, "categories": []any{}, "network_ids": []any{}, "client_macs": []any{},
			"allow_list": []any{}, "block_list": []any{}, "safe_search": []any{}, "schedule": map[string]any{"mode": "ALWAYS"},
		}),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Ad Blocking", Create: "--set categories=[ADVERTISEMENT]", Set: "--set block_list=[ads.example.com]", Filter: fieldEnabled}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: fieldEnabled, Path: fieldEnabled, Type: resourcecmd.Bool, Usage: "whether the filter is active"}),
		resourcecmd.WithEnable(fieldEnabled),
	}
}
