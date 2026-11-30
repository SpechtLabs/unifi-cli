package portprofiles

import (
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/resourcecmd"
)

// verbOptions returns the typed flags and help examples of the kind.
func verbOptions() []resourcecmd.Option {
	return []resourcecmd.Option{
		resourcecmd.WithExamples(resourcecmd.Examples{Name: "IoT", Create: "--forward native --poe auto", Set: "--poe off", Filter: `poe_mode == "off"`}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "forward", Path: "forward", Usage: "which networks the port carries", Values: []string{"all", "native", "customize", "disabled"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "poe", Path: "poe_mode", Usage: "PoE mode", Values: []string{"auto", "off", "passthrough", "24v"}}),
		resourcecmd.WithFlag(resourcecmd.Flag{Name: "isolation", Path: "isolation", Type: resourcecmd.Bool, Usage: "whether the port is isolated from other isolated ports"}),
	}
}
