package support

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"
)

// suggestionDistance is how many edits a mistyped command may be away from a
// real one to be suggested.
const suggestionDistance = 2

// Groups returns the help groups of the root command in display order.
func Groups() []*cobra.Group {
	return []*cobra.Group{
		{ID: GroupNetwork, Title: "Network:"},
		{ID: GroupMonitor, Title: "Monitoring:"},
		{ID: GroupSettings, Title: "Settings:"},
		{ID: GroupConfig, Title: "Configuration as code:"},
		{ID: GroupCLI, Title: "Contexts and CLI:"},
	}
}

// structuralAnnotation marks a command made by Structural, for the usage
// template.
const structuralAnnotation = "structural"

// bareUsage is the part of cobra's usage template that prints a runnable
// parent as both `unifi clients [flags]` and `unifi clients [command]`.
const bareUsage = `{{if .Runnable}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} [command]{{end}}`

// structuralUsage prints a structural parent the way it is used: with what
// follows it. That is a verb for a subject, a subject for a parent of
// subjects, and a command where both are mixed, as below the root. Commands
// that are not structural inherit the template and keep cobra's lines.
const structuralUsage = `{{if index .Annotations "` + structuralAnnotation + `"}}
  {{.CommandPath}} <{{$leaf := false}}{{$parent := false}}{{range .Commands}}{{if .IsAvailableCommand}}{{if .HasAvailableSubCommands}}{{$parent = true}}{{else}}{{$leaf = true}}{{end}}{{end}}{{end}}{{if and $leaf $parent}}command{{else if $parent}}subject{{else}}verb{{end}}> [flags]{{else}}` +
	bareUsage + `{{end}}`

// Structural turns a command into a pure parent: it takes no arguments and,
// when run without a subcommand, shows its help. A mistyped subcommand fails
// with suggestions instead of printing help and exiting 0. Its usage line
// reads `unifi clients <verb> [flags]` instead of the misleading
// `unifi clients [flags]`.
func Structural(cmd *cobra.Command) *cobra.Command {
	cmd.SuggestionsMinimumDistance = suggestionDistance

	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}

	cmd.Annotations[structuralAnnotation] = "true"
	cmd.SetUsageTemplate(strings.Replace(cmd.UsageTemplate(), bareUsage, structuralUsage, 1))

	cmd.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return nil
		}

		advice := []string{fmt.Sprintf("Run `%s --help` to list the available commands.", cmd.CommandPath())}
		if suggestions := cmd.SuggestionsFor(args[0]); len(suggestions) > 0 {
			advice = append([]string{fmt.Sprintf("Did you mean `%s %s`?", cmd.CommandPath(), suggestions[0])}, advice...)
		}

		return humane.New(fmt.Sprintf("%q is not a command of `%s`.", args[0], cmd.CommandPath()), advice...)
	}
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		return cmd.Help()
	}

	return cmd
}

// ExactArgs validates the number of positional arguments with an error that
// names them, for example ExactArgs("device", "port").
func ExactArgs(names ...string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) == len(names) {
			return nil
		}

		return humane.New(
			fmt.Sprintf("`%s` takes %s%s.", cmd.CommandPath(), arguments(len(names)), placeholders(names)),
			fmt.Sprintf("Run `%s --help` for examples.", cmd.CommandPath()))
	}
}

// RangeArgs validates that between minimum and len(names) arguments were
// given, naming them in the error.
func RangeArgs(minimum int, names ...string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) >= minimum && len(args) <= len(names) {
			return nil
		}

		accepted := "at most " + arguments(len(names))
		if minimum > 0 {
			accepted = number(minimum) + " to " + arguments(len(names))
		}

		return humane.New(
			fmt.Sprintf("`%s` takes %s%s.", cmd.CommandPath(), accepted, placeholders(names)),
			fmt.Sprintf("Run `%s --help` for examples.", cmd.CommandPath()))
	}
}

// placeholders lists argument names for a message, as in ": <device> <port>".
func placeholders(names []string) string {
	if len(names) == 0 {
		return ""
	}

	return ": <" + strings.Join(names, "> <") + ">"
}
