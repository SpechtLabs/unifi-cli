package ddns

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithNameHeader("Hostname"),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "home.example.net", Create: "--service cloudflare --interface wan --login home.example.net", Set: "--interface wan2"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "service", Path: "service", Usage: "DDNS provider, such as cloudflare, dyndns or noip"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "interface", Path: "interface", Usage: "WAN interface whose address is published", Values: []string{"wan", "wan2"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "login", Path: "login", Usage: "user name at the provider"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "server", Path: "server", Usage: "update server, for providers that need one"}),
	}
}
