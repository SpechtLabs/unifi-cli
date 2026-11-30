package support

import (
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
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

// placeholder is the template that names what follows a structural parent:
// a verb for a subject, a subject for a parent of subjects only, and a
// command for the root, which has both subjects and commands of its own.
const placeholder = `<{{if not .HasParent}}command{{else}}{{$verbs := false}}{{range .Commands}}{{if and .IsAvailableCommand (not .HasAvailableSubCommands)}}{{$verbs = true}}{{end}}{{end}}{{if $verbs}}verb{{else}}subject{{end}}{{end}}>`

// structuralUsage prints a structural parent the way it is used: with what
// follows it. Commands that are not structural inherit the template and
// keep cobra's lines.
const structuralUsage = `{{if index .Annotations "` + structuralAnnotation + `"}}
  {{.CommandPath}} ` + placeholder + ` [flags]{{else}}` + bareUsage + `{{end}}`

// The footer of cobra's usage template, and the same with the placeholder
// the usage line uses, so that help reads `unifi clients <verb>` in both
// places.
const (
	bareFooter       = `Use "{{.CommandPath}} [command] --help" for more information about a command.`
	structuralFooter = `{{if index .Annotations "` + structuralAnnotation + `"}}Use "{{.CommandPath}} ` + placeholder +
		` --help" for more information about a {{if not .HasParent}}command{{else}}verb{{end}}.{{else}}` + bareFooter + `{{end}}`
)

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
	template := strings.Replace(cmd.UsageTemplate(), bareUsage, structuralUsage, 1)
	cmd.SetUsageTemplate(strings.Replace(template, bareFooter, structuralFooter, 1))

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

		if mistake := SwitchMistake(cmd, args); mistake != nil {
			return mistake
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

		if mistake := SwitchMistake(cmd, args); mistake != nil {
			return mistake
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

// CompleteNoFiles keeps the shell from offering file names where a command
// takes no positional argument. Cobra falls back to file completion for
// every command without a completion function, which is wrong for
// `unifi version <Tab>` and for a subject that only has verbs.
//
// It walks the tree below root and gives every command that accepts no
// argument, and has no completion of its own, one that completes nothing.
// The root command calls it once, after every command was added, so that a
// new command is covered without its author thinking of it.
func CompleteNoFiles(root *cobra.Command) {
	for _, cmd := range root.Commands() {
		CompleteNoFiles(cmd)
	}

	if root.ValidArgsFunction != nil || len(root.ValidArgs) > 0 || !takesNoArguments(root) {
		return
	}

	root.ValidArgsFunction = cobra.NoFileCompletions
}

// takesNoArguments reports whether a command's validator accepts an empty
// argument list and rejects a single argument. A command without a
// validator takes anything.
func takesNoArguments(cmd *cobra.Command) bool {
	if cmd.Args == nil {
		return false
	}

	return cmd.Args(cmd, nil) == nil && cmd.Args(cmd, []string{"argument"}) != nil
}

// switchValues are the words people write after a switch, expecting them to
// be its value.
func switchValues() []string {
	return []string{"true", "false", "yes", "no", "on", "off"}
}

// SwitchMistake recognizes `--enabled false`: a switch followed by its
// value as a separate word. A boolean flag takes no such word; the word
// becomes a positional argument, and the command then complains about its
// number of arguments, which says nothing about the actual mistake.
// Argument validators call SwitchMistake first when the count is wrong. It
// returns nil when the arguments do not look like that mistake.
func SwitchMistake(cmd *cobra.Command, args []string) humane.Error {
	value := ""

	for _, argument := range args {
		if slices.Contains(switchValues(), strings.ToLower(argument)) {
			value = strings.ToLower(argument)
		}
	}

	if value == "" {
		return nil
	}

	switches := []string{}

	cmd.Flags().Visit(func(flag *pflag.Flag) {
		if flag.Value.Type() == "bool" && flag.Name != FlagYes {
			switches = append(switches, flag.Name)
		}
	})

	if len(switches) == 0 {
		return nil
	}

	// A switch only knows true and false.
	written := "true"
	if value == "false" || value == "no" || value == "off" {
		written = "false"
	}

	name := switches[len(switches)-1]

	return humane.New(fmt.Sprintf("`--%s` is a switch: write `--%s=%s`.", name, name, written),
		fmt.Sprintf("A switch takes its value after an equals sign, not as a separate word; `--%s` alone means true.", name),
		fmt.Sprintf("Run `%s --help` for examples.", cmd.CommandPath()))
}

// mutatingVerbs are the verbs of the shared vocabulary that change
// something on the controller or in the configuration.
func mutatingVerbs() []string {
	return []string{
		"create", "set", "edit", "delete", "rename", "enable", "disable", "restart", "adopt", "forget", "locate",
		"upgrade", "block", "unblock", "reconnect", "cycle", "poe", "revoke", "apply", "use", "init", "new", "logout",
	}
}

// Mutating marks a command as one that changes something: it accepts
// --yes, and -y unless the command already uses that letter for something
// else, so that a script can pass the flag to every such command without
// knowing which of them ask for confirmation. A command that never asks
// accepts the flag and ignores it.
func Mutating(cmd *cobra.Command) *cobra.Command {
	const usage = "do not ask for confirmation; accepted by every command that changes something"

	switch {
	case cmd.Flags().Lookup(FlagYes) != nil:
	case cmd.Flags().ShorthandLookup("y") != nil:
		cmd.Flags().Bool(FlagYes, false, usage)
	default:
		cmd.Flags().BoolP(FlagYes, "y", false, usage)
	}

	return cmd
}

// MarkMutatingVerbs applies Mutating to every runnable command below root
// that is named after a mutating verb of the shared vocabulary. The root
// command calls it once, after every command was added, so that the rule
// holds for the whole tree and for commands added later.
func MarkMutatingVerbs(root *cobra.Command) {
	for _, cmd := range root.Commands() {
		MarkMutatingVerbs(cmd)
	}

	if root.Runnable() && !root.HasSubCommands() && slices.Contains(mutatingVerbs(), root.Name()) {
		Mutating(root)
	}
}

// helpWidth is the width help text is laid out for.
const helpWidth = 80

// fieldGap separates the columns of a field list.
const fieldGap = 2

// FieldList lays a list of field names out for a command's long help: in
// aligned columns that fit 80 characters, indented like an example, read
// row by row. One unwrapped line of thirty comma-separated names is what it
// replaces.
func FieldList(fields []string) string {
	const indent = "  "

	widest := 0
	for _, field := range fields {
		widest = max(widest, len(field))
	}

	perRow := max(1, (helpWidth-len(indent)+fieldGap)/(widest+fieldGap))
	lines := []string{}

	for start := 0; start < len(fields); start += perRow {
		row := fields[start:min(start+perRow, len(fields))]
		cells := make([]string, 0, len(row))

		for index, field := range row {
			if index < len(row)-1 {
				field += strings.Repeat(" ", widest-len(field))
			}

			cells = append(cells, field)
		}

		lines = append(lines, indent+strings.Join(cells, strings.Repeat(" ", fieldGap)))
	}

	return strings.Join(lines, "\n")
}

// ChoiceArg validates a single positional argument that is one of a fixed
// set of words. Without the argument, or with too many, the error lists the
// choices, so that `unifi prompt init` alone answers "init what?".
func ChoiceArg(name string, choices ...string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) == 1 {
			return nil
		}

		return humane.New(
			fmt.Sprintf("`%s` takes one argument: <%s>.", cmd.CommandPath(), name),
			fmt.Sprintf("Choose one of: %s.", strings.Join(choices, ", ")),
			fmt.Sprintf("Run `%s --help` for examples.", cmd.CommandPath()))
	}
}

// DefaultVerb makes a subject run one of its verbs when no verb is named,
// as `unifi events` runs `unifi events get` and `unifi events --limit 3`
// runs `unifi events get --limit 3`. Use it for a subject that has one
// obvious thing to do; every other subject shows its help. The subject's
// long help should say so.
//
// The subject takes over the verb's flags, the very same ones, so a value
// set on the subject is the value the verb reads, and the flags complete
// on both. Arguments that the verb accepts are handed to it; anything else
// is a mistyped verb, as on every subject.
func DefaultVerb(subject, verb *cobra.Command) *cobra.Command {
	subject.Flags().AddFlagSet(verb.Flags())

	notAVerb := subject.Args

	subject.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 || verb.Args == nil || verb.Args(verb, args) == nil {
			return nil
		}

		return notAVerb(cmd, args)
	}

	subject.RunE = func(cmd *cobra.Command, args []string) error {
		// The global flags were parsed on the subject; merging makes the
		// verb see them.
		verb.InheritedFlags()
		verb.SetContext(cmd.Context())

		return verb.RunE(verb, args)
	}

	if complete := verb.ValidArgsFunction; complete != nil {
		subject.ValidArgsFunction = func(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			return complete(verb, args, toComplete)
		}
	}

	return subject
}
