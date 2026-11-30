package prompt

import (
	"fmt"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// suggestionDistance is how many edits a mistyped verb may be away from the
// verb that is suggested for it.
const suggestionDistance = 2

// NewCommand returns the `unifi prompt` subject. Run without a verb it
// prints the segment, exactly like `unifi prompt show`.
func NewCommand(optionFunctions ...Option) *cobra.Command {
	opts := resolveOptions(optionFunctions)
	cfg := &showConfig{application: opts.application}

	cmd := &cobra.Command{
		Use:     "prompt",
		Short:   "Show the current context in your shell prompt",
		Long:    showLong + "\n\nSet it up with `unifi prompt init <starship|oh-my-posh|zsh|bash|fish|powershell>`.",
		GroupID: support.GroupCLI,
		Example: "  unifi prompt\n" +
			"  unifi prompt --format '{context} · {site}'\n" +
			"  unifi prompt --check && echo \"a context is selected\"\n" +
			"  unifi prompt init starship >> ~/.config/starship.toml",
		Args: noVerbArgs,
		// cobra only defaults this on the path of its own "unknown command"
		// error; noVerbArgs asks for suggestions itself.
		SuggestionsMinimumDistance: suggestionDistance,
		ValidArgsFunction:          completion.None,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runShow(cmd, cfg)
		},
	}

	addShowFlags(cmd, cfg)

	cmd.AddCommand(
		newShowCommand(opts),
		newInitCommand(opts),
	)

	return cmd
}

// noVerbArgs rejects positional arguments of bare `unifi prompt`, which can
// only be a mistyped verb, and suggests the verb that was meant.
func noVerbArgs(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}

	advice := []string{
		"Run `unifi prompt` without arguments to print the segment.",
		fmt.Sprintf("Run `%s --help` to list the available commands.", cmd.CommandPath()),
	}
	if suggestions := cmd.SuggestionsFor(args[0]); len(suggestions) > 0 {
		advice = append([]string{fmt.Sprintf("Did you mean `%s %s`?", cmd.CommandPath(), suggestions[0])}, advice...)
	}

	return humane.New(fmt.Sprintf("%q is not a command of `%s`.", args[0], cmd.CommandPath()), advice...)
}
