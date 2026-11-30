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
		GroupID: support.GroupMonitor,
	})

	cmd.AddCommand(newGetCommand(opts))

	return cmd
}
