package radius

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "Default", Create: "--vlan=true", Set: "--vlan=false"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "vlan", Path: "vlan_enabled", Type: resourcecmd.Bool, Usage: "whether RADIUS may assign clients to VLANs"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "builtin-server", Path: "use_usg_auth_server", Type: resourcecmd.Bool, Usage: "whether the gateway's built-in RADIUS server is used"}),
	}
}
