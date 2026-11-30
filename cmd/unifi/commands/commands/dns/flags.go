package dns

import (
	"fmt"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithCreateDefaults(map[string]any{"enabled": true}),
		resourcecmd.WithNameHeader("Domain"),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "nas.home.arpa", Create: "--type A_RECORD --value 192.168.40.10", Set: "--value 192.168.40.11", Filter: `type == "A_RECORD"`}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "type", Path: "type", Usage: "record type", Enum: []string{"A_RECORD", "AAAA_RECORD", "CNAME_RECORD", "MX_RECORD", "TXT_RECORD", "SRV_RECORD", "FORWARD_DOMAIN"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "value", PathFunc: valuePath, Usage: "the record's address, target domain or DNS server, depending on its type"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "ttl", Path: "ttlSeconds", Type: resourcecmd.Int, Range: resourcecmd.Between(0, 2147483647), Usage: "time to live in seconds"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "enabled", Path: "enabled", Type: resourcecmd.Bool, Usage: "whether the record is active"}),
		resourcecmd.WithEnable("enabled"),
	}
}

// valuePath returns the field that holds a DNS policy's value, which depends
// on the policy's type.
func valuePath(spec map[string]any) string {
	switch fmt.Sprint(spec["type"]) {
	case "AAAA_RECORD":
		return "ipv6Address"
	case "CNAME_RECORD":
		return "targetDomain"
	case "FORWARD_DOMAIN":
		return "ipAddress"
	}

	return "ipv4Address"
}
