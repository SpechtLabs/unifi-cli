package prompt

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	promptsegment "github.com/spechtlabs/unifi-cli/pkg/prompt"
)

// newInitCommand returns `unifi prompt init`.
func newInitCommand(_ *options) *cobra.Command {
	return &cobra.Command{
		Use:   "init <" + strings.Join(promptsegment.Targets(), "|") + ">",
		Short: "Print the snippet that adds the segment to a prompt",
		Long: "Print the snippet that adds the unifi segment to a prompt manager or\n" +
			"a shell's own prompt. The first lines of every snippet say where it goes.\n\n" +
			"The snippet is written to standard output unchanged, so it can be\n" +
			"appended to the file it belongs in.",
		Example: "  unifi prompt init starship >> ~/.config/starship.toml\n" +
			"  unifi prompt init zsh >> ~/.zshrc\n" +
			"  unifi prompt init bash >> ~/.bashrc\n" +
			"  unifi prompt init fish >> ~/.config/fish/config.fish\n" +
			"  unifi prompt init oh-my-posh\n" +
			"  unifi prompt init powershell | Out-File -Append $PROFILE",
		Args: support.ChoiceArg("target", promptsegment.Targets()...),
		ValidArgsFunction: completion.FirstArg(completion.Fixed(
			string(promptsegment.Starship)+"\tStarship custom module",
			string(promptsegment.OhMyPosh)+"\toh-my-posh command segment",
			string(promptsegment.Zsh)+"\tzsh right prompt",
			string(promptsegment.Bash)+"\tbash PS1 prefix",
			string(promptsegment.Fish)+"\tfish right prompt",
			string(promptsegment.PowerShell)+"\tPowerShell prompt function",
		)),
		RunE: func(cmd *cobra.Command, args []string) error {
			snippet, snippetErr := promptsegment.Snippet(args[0])
			if snippetErr != nil {
				return snippetErr
			}

			if _, writeErr := fmt.Fprint(cmd.OutOrStdout(), snippet); writeErr != nil {
				return humane.Wrap(writeErr, "The snippet could not be written.",
					"Check that the terminal or the pipe the command writes to is still open.")
			}

			return nil
		},
	}
}
