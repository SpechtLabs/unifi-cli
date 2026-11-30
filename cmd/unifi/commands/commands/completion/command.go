// Package completion implements `unifi completion`, which prints the shell
// completion script for bash, zsh, fish or PowerShell. It replaces cobra's
// built-in completion command so that the help reads like the rest of unifi.
package completion

import (
	"fmt"
	"io"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	shellcompletion "github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
)

// Shell names a shell a completion script exists for.
type Shell string

// The supported shells.
const (
	Bash       Shell = "bash"
	Zsh        Shell = "zsh"
	Fish       Shell = "fish"
	PowerShell Shell = "powershell"
)

// powerShellAlias is accepted as another spelling of PowerShell.
const powerShellAlias = "pwsh"

// long is the command's description, with the installation steps per shell.
const long = "Print the shell completion script for unifi.\n\n" +
	"Completion covers commands and flags, and also the things they name:\n" +
	"contexts, sites, clients, devices, ports and themes are completed live\n" +
	"from your configuration and controller.\n\n" +
	"Bash (needs the bash-completion package):\n\n" +
	"  # this session\n" +
	"  source <(unifi completion bash)\n" +
	"  # every session, Linux\n" +
	"  unifi completion bash > /etc/bash_completion.d/unifi\n" +
	"  # every session, macOS with Homebrew\n" +
	"  unifi completion bash > \"$(brew --prefix)/etc/bash_completion.d/unifi\"\n\n" +
	"Zsh (needs `autoload -U compinit; compinit` in ~/.zshrc):\n\n" +
	"  # this session\n" +
	"  source <(unifi completion zsh)\n" +
	"  # every session\n" +
	"  unifi completion zsh > \"${fpath[1]}/_unifi\"\n\n" +
	"Fish:\n\n" +
	"  # this session\n" +
	"  unifi completion fish | source\n" +
	"  # every session\n" +
	"  unifi completion fish > ~/.config/fish/completions/unifi.fish\n\n" +
	"PowerShell:\n\n" +
	"  # this session\n" +
	"  unifi completion powershell | Out-String | Invoke-Expression\n" +
	"  # every session\n" +
	"  unifi completion powershell >> $PROFILE\n\n" +
	"Start a new shell after installing the script for every session."

// shells returns the supported shells in display order.
func shells() []string {
	return []string{string(Bash), string(Zsh), string(Fish), string(PowerShell)}
}

// NewCommand returns the `unifi completion` command.
func NewCommand(options ...Option) *cobra.Command {
	_ = newConfig(options...)

	return &cobra.Command{
		Use:     "completion <" + strings.Join(shells(), "|") + ">",
		Short:   "Print the shell completion script",
		Long:    long,
		GroupID: support.GroupCLI,
		Example: "  source <(unifi completion zsh)\n" +
			"  unifi completion bash > /etc/bash_completion.d/unifi\n" +
			"  unifi completion fish > ~/.config/fish/completions/unifi.fish\n" +
			"  unifi completion powershell >> $PROFILE",
		Args: support.ExactArgs("shell"),
		ValidArgsFunction: shellcompletion.FirstArg(shellcompletion.Fixed(
			string(Bash)+"\tGNU Bourne-Again shell",
			string(Zsh)+"\tZ shell",
			string(Fish)+"\tfriendly interactive shell",
			string(PowerShell)+"\tPowerShell",
		)),
		DisableFlagsInUseLine: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return generate(cmd.Root(), cmd.OutOrStdout(), args[0])
		},
	}
}

// generate writes the completion script of a shell for the command tree
// below root.
func generate(root *cobra.Command, writer io.Writer, shell string) humane.Error {
	var generateErr error

	switch Shell(strings.ToLower(strings.TrimSpace(shell))) {
	case Bash:
		generateErr = root.GenBashCompletionV2(writer, true)
	case Zsh:
		generateErr = root.GenZshCompletion(writer)
	case Fish:
		generateErr = root.GenFishCompletion(writer, true)
	case PowerShell, powerShellAlias:
		generateErr = root.GenPowerShellCompletionWithDesc(writer)
	default:
		return humane.New(fmt.Sprintf("There is no completion script for the shell %q.", shell),
			fmt.Sprintf("Use one of: %s.", strings.Join(shells(), ", ")),
			"Run `unifi completion --help` for the installation steps of each shell.")
	}

	if generateErr != nil {
		return humane.Wrap(generateErr, fmt.Sprintf("The %s completion script could not be written.", shell),
			"Check that the terminal, pipe or file the command writes to is still open and writable.")
	}

	return nil
}
