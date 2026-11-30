package ctx

import (
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// NewCommand returns the `unifi ctx` subject.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)

	cmd := support.Structural(&cobra.Command{
		Use:     "ctx",
		Aliases: []string{"context", "contexts"},
		Short:   "List, switch and edit contexts",
		Long: "List, switch and edit contexts.\n\n" +
			"A context names a combination of an account (how to authenticate), a\n" +
			"controller (what to talk to) and a default site. `unifi login` creates\n" +
			"them; every command acts on the current context unless `--context` names\n" +
			"another one.",
		GroupID: support.GroupCLI,
	})

	cmd.AddCommand(
		newGetCommand(opts),
		newCurrentCommand(opts),
		newUseCommand(opts),
		newDescribeCommand(opts),
		newSetCommand(opts),
		newRenameCommand(opts),
		newDeleteCommand(opts),
	)

	return cmd
}
