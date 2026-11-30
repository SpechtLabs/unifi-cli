package knownclients

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithNameHeader("MAC"),
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "aa:bb:cc:dd:ee:ff", Create: "--alias \"Living Room TV\"", Set: "--fixed-ip 192.168.20.50", Filter: "blocked=true"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "alias", Path: "name", Usage: "name shown instead of the hostname"}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "fixed-ip", Path: "fixed_ip", Usage: "IP address DHCP always hands to the client", Implies: map[string]any{"use_fixedip": true}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "note", Path: "note", Usage: "free-text note", Implies: map[string]any{"noted": true}}),
	}
}
