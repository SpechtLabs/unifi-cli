package events

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the `unifi events` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:     "events",
		Aliases: []string{"event", "logs"},
		Short:   "Read and follow the system log and the audit log",
		Long: "Read and follow the controller's system log and its audit log.\n\n" +
			"`unifi events` alone is `unifi events get`: the newest events of the\n" +
			"system log. It takes the flags of `get`, so\n" +
			"`unifi events --follow` works as well.",
		GroupID: support.GroupMonitor,
	})

	get := newGetCommand(opts)
	cmd.AddCommand(get)

	return support.DefaultVerb(cmd, get)
}
