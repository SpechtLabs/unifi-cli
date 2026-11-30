package networks

import (
	"fmt"
	"net/netip"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{"management": "GATEWAY", "enabled": true, "isolationEnabled": false, "internetAccessEnabled": true, "mdnsForwardingEnabled": false, "cellularBackupEnabled": false}),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "IoT", Create: "--vlan 20 --subnet 192.168.20.1/24", Set: "--vlan 21", Filter: "vlanId >= 20"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "vlan", Path: "vlanId", Type: resourcecmd.Int, Range: resourcecmd.Between(1, 4094), Usage: "VLAN ID"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "subnet", Set: setSubnet, Usage: "gateway address and prefix length in CIDR notation, such as 192.168.20.1/24"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "gateway", Path: pathGateway, Usage: "IPv4 address of the gateway inside the subnet"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "management", Path: "management", Usage: "who manages the network", Enum: []string{"GATEWAY", "SWITCH", "UNMANAGED"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "enabled", Path: "enabled", Type: resourcecmd.Bool, Usage: "whether the network is enabled"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "isolated", Path: "isolationEnabled", Type: resourcecmd.Bool, Usage: "whether the network is isolated from the other networks"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "internet", Path: "internetAccessEnabled", Type: resourcecmd.Bool, Usage: "whether the network may reach the internet"}),
		resourcecmd.WithEnable("enabled"),
	}
}

// pathGateway is where a network keeps its gateway address.
const pathGateway = "ipv4Configuration.hostIpAddress"

// setSubnet fills a network's gateway address and prefix length from one
// value in CIDR notation. The controller keeps a subnet as these two fields.
// Given the network's own address, as in 192.168.20.0/24, the gateway
// becomes the first address in it.
func setSubnet(spec map[string]any, value string) humane.Error {
	prefix, parseErr := netip.ParsePrefix(value)
	if parseErr != nil || !prefix.Addr().Is4() {
		return humane.New(fmt.Sprintf("%q is not an IPv4 subnet in CIDR notation.", value),
			"Pass the gateway's address and the prefix length, for example `--subnet 192.168.20.1/24`.")
	}

	gateway := prefix.Addr()
	if gateway == prefix.Masked().Addr() && prefix.Bits() < 31 {
		gateway = gateway.Next()
	}

	configuration, isObject := spec["ipv4Configuration"].(map[string]any)
	if !isObject {
		configuration = map[string]any{}
		spec["ipv4Configuration"] = configuration
	}

	configuration["hostIpAddress"] = gateway.String()
	configuration["prefixLength"] = prefix.Bits()

	return nil
}
