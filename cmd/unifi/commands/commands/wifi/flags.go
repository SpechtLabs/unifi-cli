package wifi

import (
	"strings"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{"type": "STANDARD", "enabled": true, "hideName": false, "clientIsolationEnabled": false}),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Guest", Create: "--network Guest --security WPA2_PERSONAL --passphrase-stdin < passphrase.txt", Set: "--hidden=true", Filter: "enabled && !hideName"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "network", Path: "network.networkId", Usage: "network the clients land on, by name", Reference: resource.KindNetwork, Implies: map[string]any{"network.type": "SPECIFIC"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "security", Path: "securityConfiguration.type", Usage: "security mode", Values: []string{"OPEN", "WPA2_PERSONAL", "WPA3_PERSONAL", "WPA2_WPA3_PERSONAL", "WPA2_ENTERPRISE", "WPA3_ENTERPRISE"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "hidden", Path: "hideName", Type: resourcecmd.Bool, Usage: "whether the SSID is hidden from scans"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "client-isolation", Path: "clientIsolationEnabled", Type: resourcecmd.Bool, Usage: "whether clients are kept from talking to each other"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "band-steering", Path: "bandSteeringEnabled", Type: resourcecmd.Bool, Usage: "whether capable clients are steered to 5 GHz"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "enabled", Path: "enabled", Type: resourcecmd.Bool, Usage: "whether the SSID is broadcast"}),
		resourcecmd.WithEnable("enabled"),
		resourcecmd.WithSecretInput(resourcecmd.SecretInput{
			Name: "passphrase", Path: "securityConfiguration.passphrase", Label: "WiFi passphrase",
			MinLength: passphraseMin, MaxLength: passphraseMax, Needed: needsPassphrase,
		}),
	}
}

// The length of a WPA passphrase, in characters.
const (
	passphraseMin = 8
	passphraseMax = 63
)

// needsPassphrase reports whether a WiFi network uses a personal security
// mode, which is nothing without a passphrase.
func needsPassphrase(spec map[string]any) bool {
	security, _ := spec["securityConfiguration"].(map[string]any)
	mode, _ := security["type"].(string)

	return strings.HasSuffix(mode, "_PERSONAL")
}
