package docs

import (
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// indexFile is the page that lists all the others. The documentation website
// serves a directory's README.md as its index.
const indexFile = "README.md"

// otherGroup titles the commands that belong to no help group.
const otherGroup = "Other"

// page is one rendered Markdown file.
type page struct {
	file    string
	content string
}

// pages renders the whole reference of a command tree: the index first, then
// one page per top-level command in name order.
func pages(root *cobra.Command) []page {
	commands := documented(root)

	rendered := make([]page, 0, len(commands)+1)
	rendered = append(rendered, page{file: indexFile, content: indexPage(root, commands)})

	for _, command := range commands {
		rendered = append(rendered, page{file: fileName(command), content: commandPage(root, command)})
	}

	return rendered
}

// documented returns the subcommands of a command that belong in the
// reference, sorted by name: everything a user can run, without hidden
// commands and without cobra's help command.
func documented(parent *cobra.Command) []*cobra.Command {
	commands := []*cobra.Command{}

	for _, command := range parent.Commands() {
		if command.Hidden || command.Deprecated != "" || command.Name() == "help" {
			continue
		}

		commands = append(commands, command)
	}

	slices.SortFunc(commands, func(left, right *cobra.Command) int {
		return strings.Compare(left.Name(), right.Name())
	})

	return commands
}

// fileName returns the file of a top-level command's page.
func fileName(command *cobra.Command) string {
	return command.Name() + ".md"
}

// indexPage renders README.md: the commands by help group and the global
// flags.
func indexPage(root *cobra.Command, commands []*cobra.Command) string {
	doc := &document{}
	doc.frontMatter("CLI reference")
	doc.paragraph("Every command of `" + root.Name() + "`, generated from the binary's own help with `" +
		root.Name() + " docs generate`. Each page covers one top-level command with all of its subcommands.")
	doc.prose(root.Long)

	for _, group := range groups(root, commands) {
		doc.section(group.title)

		items := make([]string, 0, len(group.commands))
		for _, command := range group.commands {
			items = append(items, "[`"+command.CommandPath()+"`]("+fileName(command)+"): "+inline(command.Short))
		}

		doc.list(items)
	}

	if global := flagRows(root.PersistentFlags()); len(global) > 0 {
		doc.section("Global flags")
		doc.paragraph("These flags are accepted by every command.")
		doc.flagTable(global)
	}

	return doc.String()
}

// commandGroup is one help group with its commands.
type commandGroup struct {
	title    string
	commands []*cobra.Command
}

// groups sorts commands into the root's help groups, in the order the root
// declares them. Commands without a group come last.
func groups(root *cobra.Command, commands []*cobra.Command) []commandGroup {
	grouped := []commandGroup{}

	for _, group := range root.Groups() {
		members := []*cobra.Command{}

		for _, command := range commands {
			if command.GroupID == group.ID {
				members = append(members, command)
			}
		}

		if len(members) > 0 {
			grouped = append(grouped, commandGroup{title: strings.TrimSuffix(group.Title, ":"), commands: members})
		}
	}

	ungrouped := []*cobra.Command{}

	for _, command := range commands {
		if command.GroupID == "" || !root.ContainsGroup(command.GroupID) {
			ungrouped = append(ungrouped, command)
		}
	}

	if len(ungrouped) > 0 {
		grouped = append(grouped, commandGroup{title: otherGroup, commands: ungrouped})
	}

	return grouped
}

// commandPage renders the page of one top-level command: the command itself,
// then every subcommand below it, depth first in name order.
func commandPage(root, command *cobra.Command) string {
	doc := &document{}
	doc.frontMatter(command.CommandPath())
	doc.paragraph(sentence(inline(command.Short)))

	below := descendants(command)
	doc.describe(root, command, len(below) > 0)

	if len(below) > 0 {
		doc.section("Commands")

		items := make([]string, 0, len(below))
		for _, descendant := range below {
			items = append(items, "[`"+descendant.CommandPath()+"`](#"+anchor(descendant.CommandPath())+"): "+inline(descendant.Short))
		}

		doc.list(items)

		for _, descendant := range below {
			doc.section(descendant.CommandPath())
			doc.paragraph(sentence(inline(descendant.Short)))
			doc.describe(root, descendant, len(documented(descendant)) > 0)
		}
	}

	if global := flagRows(root.PersistentFlags()); len(global) > 0 {
		doc.section("Global flags")
		doc.paragraph("These flags are accepted by every command.")
		doc.flagTable(global)
	}

	return doc.String()
}

// descendants lists every documented command below a command, depth first in
// name order.
func descendants(command *cobra.Command) []*cobra.Command {
	children := documented(command)
	listed := make([]*cobra.Command, 0, len(children))

	for _, child := range children {
		listed = append(listed, child)
		listed = append(listed, descendants(child)...)
	}

	return listed
}

// describe adds the body of one command: usage, aliases, description,
// examples, flags and the flags it inherits from parents other than the root.
// A parent that only groups subcommands gets no usage line of its own; one
// that also runs by itself, with flags of its own, does.
func (doc *document) describe(root, command *cobra.Command, parent bool) {
	local := flagRows(command.NonInheritedFlags())
	if command == root {
		local = nil
	}

	if command.Runnable() && (!parent || len(flagRows(command.LocalNonPersistentFlags())) > 0) {
		doc.label("Usage")
		doc.code("text", command.UseLine())
	}

	if len(command.Aliases) > 0 {
		aliases := make([]string, 0, len(command.Aliases))
		for _, alias := range command.Aliases {
			aliases = append(aliases, "`"+alias+"`")
		}

		doc.paragraph("**Aliases:** " + strings.Join(aliases, ", "))
	}

	doc.prose(command.Long)

	if command.Example != "" {
		doc.label("Examples")
		doc.code("sh", dedent(command.Example))
	}

	if len(local) > 0 {
		doc.label("Flags")
		doc.flagTable(local)
	}

	inherited := []flagRow{}

	for _, row := range flagRows(command.InheritedFlags()) {
		if root.PersistentFlags().Lookup(row.name) == nil {
			inherited = append(inherited, row)
		}
	}

	if len(inherited) > 0 {
		doc.label("Inherited flags")
		doc.flagTable(inherited)
	}
}

// flagRow is one line of a flag table.
type flagRow struct {
	name        string
	flag        string
	description string
}

// flagRows describes the visible flags of a set in name order. The help flag
// is left out: every command has it.
func flagRows(flags *pflag.FlagSet) []flagRow {
	rows := []flagRow{}

	flags.VisitAll(func(flag *pflag.Flag) {
		if flag.Hidden || flag.Deprecated != "" || flag.Name == "help" {
			return
		}

		placeholder, usage := pflag.UnquoteUsage(flag)

		spelled := "--" + flag.Name
		if placeholder != "" {
			spelled += " <" + placeholder + ">"
		}

		cell := "`" + spelled + "`"
		if flag.Shorthand != "" && flag.ShorthandDeprecated == "" {
			cell = "`-" + flag.Shorthand + "`, " + cell
		}

		description := inline(usage)
		if value, shown := defaultValue(flag.DefValue); shown {
			description += " (default `" + value + "`)"
		}

		rows = append(rows, flagRow{name: flag.Name, flag: cell, description: description})
	})

	slices.SortFunc(rows, func(left, right flagRow) int { return strings.Compare(left.name, right.name) })

	return rows
}

// defaultValue returns a flag's default when it is worth documenting, which
// the zero value of its type is not.
func defaultValue(value string) (string, bool) {
	switch value {
	case "", "false", "0", "0s", "[]":
		return "", false
	}

	return value, true
}
