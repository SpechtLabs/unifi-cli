package shell

import (
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

// maxHelpNames caps how many known names "?" lists below an argument.
const maxHelpNames = 8

// endOfLine is the help entry for a command that is complete as typed.
const endOfLine = "<cr>"

// Help answers "?": it lists what can follow the given text, without
// running anything. Text that ends in a blank asks for the next word;
// otherwise the last word is taken as the beginning of one. A line that
// cannot be parsed up to there yields a marker instead.
func (shell *Shell) Help(text string) []Block {
	current := contextAt(text, len(text))

	if current.pipe {
		if !current.first {
			return []Block{HelpList{Entries: []HelpEntry{{Text: "<pattern>", Description: "Text or regular expression, ignoring case; quote it when it holds `|`"}}}}
		}

		return []Block{HelpList{Entries: pipeHelp(current.partial.text)}}
	}

	result := walk(shell.grammar.levelFor(shell.top()), text, current.done, shell.cachedNames)
	if result.fault != nil {
		return shell.helpFault(*result.fault)
	}

	entries := shell.helpEntries(result, current.partial)

	if len(entries) == 0 {
		fault := SyntaxError{Kind: SyntaxInvalid, Line: text, Position: current.partial.start, Word: current.partial.text}

		return shell.helpFault(fault)
	}

	return []Block{HelpList{Entries: entries}}
}

// helpFault renders a syntax error found while looking for help.
func (shell *Shell) helpFault(fault SyntaxError) []Block {
	return []Block{Marker{
		Indent:   format.Width(shell.Prompt().String()),
		Position: format.Width(fault.Line[:min(fault.Position, len(fault.Line))]),
		Message:  fault.Error(),
		Hints:    fault.Advice(),
	}}
}

// helpEntries lists the words that can follow at a position of the grammar,
// narrowed to those the partial word begins.
func (shell *Shell) helpEntries(result parsed, partial token) []HelpEntry {
	entries := []HelpEntry{}
	wanted := strings.ToLower(partial.text)

	for _, next := range result.level {
		if next.word != "" {
			if !partial.quoted && strings.HasPrefix(next.word, wanted) {
				entries = append(entries, HelpEntry{Text: next.word, Description: next.help})
			}

			continue
		}

		entries = append(entries, HelpEntry{Text: next.display(), Description: next.help})
		entries = append(entries, shell.helpNames(next.source, result.args, wanted)...)
	}

	if partial.text == "" && result.last() != nil && result.last().complete() {
		entries = append(entries,
			HelpEntry{Text: "|", Description: "Filter the output: " + describeFilters()},
			HelpEntry{Text: endOfLine, Description: "Run the command"},
		)
	}

	return entries
}

// helpNames lists a few known names for an argument, indented below it.
func (shell *Shell) helpNames(from source, args arguments, prefix string) []HelpEntry {
	candidates := nameCandidates(shell.cachedNames(from, args), prefix, "")
	entries := make([]HelpEntry, 0, maxHelpNames+1)

	for index, candidate := range candidates {
		if index == maxHelpNames {
			entries = append(entries, HelpEntry{Text: "  ...", Description: ""})
			break
		}

		entries = append(entries, HelpEntry{Text: "  " + candidate.Text})
	}

	return entries
}

// ReferenceCommand is one command of the reference.
type ReferenceCommand struct {
	// Syntax is the command with its arguments, as in
	// "show interfaces <device> status".
	Syntax string

	// Description says what the command does.
	Description string
}

// ReferenceSection lists the commands of one mode.
type ReferenceSection struct {
	// Mode is the mode's name, as in "Interface mode".
	Mode string

	// Prompt shows what the prompt of the mode looks like.
	Prompt string

	// Enter says how the mode is entered.
	Enter string

	// Commands are the mode's commands in grammar order.
	Commands []ReferenceCommand
}

// Reference returns the command reference of the shell, generated from the
// same grammar that parses lines. The documentation renders it.
func Reference() []ReferenceSection {
	tree := newGrammar()

	return []ReferenceSection{
		{Mode: "Exec mode", Prompt: "home/Default>", Enter: "The shell starts here.", Commands: referenceOf(tree.exec)},
		{Mode: "Configuration mode", Prompt: "home/Default(config)#", Enter: "configure terminal", Commands: referenceOf(tree.config)},
		{Mode: "Interface mode", Prompt: "home/Default(config-if:Core Switch/NAS)#", Enter: "interface <device> <port>", Commands: referenceOf(tree.port)},
		{Mode: "Device mode", Prompt: "home/Default(config-device:Core Switch)#", Enter: "device <device>", Commands: referenceOf(tree.device)},
		{Mode: "Client mode", Prompt: "home/Default(config-client:nas)#", Enter: "client <client>", Commands: referenceOf(tree.client)},
		{
			Mode: "Resource mode", Prompt: "home/Default(config-network:IoT)#", Enter: "network <name>, wifi <name> or resource <kind> <name>",
			Commands: referenceOf(tree.networks),
		},
		{Mode: "Output filters", Prompt: "show clients | include nas", Enter: "Append to any command.", Commands: referencePipes()},
	}
}

// referenceOf lists every complete command below a level.
func referenceOf(level []*node) []ReferenceCommand {
	commands := []ReferenceCommand{}

	for _, next := range level {
		commands = next.reference(commands, nil, next.help)
	}

	return commands
}

// reference walks the node and records every command that ends in its
// subtree. A link into another mode's grammar is recorded as one line.
func (current *node) reference(commands []ReferenceCommand, prefix []string, keywordHelp string) []ReferenceCommand {
	words := append(append([]string{}, prefix...), current.display())

	if current.word != "" {
		keywordHelp = current.help
	}

	if current.complete() {
		description := current.summary
		if description == "" {
			description = keywordHelp
		}

		commands = append(commands, ReferenceCommand{Syntax: strings.Join(words, " "), Description: description})
	}

	if current.link {
		return append(commands, ReferenceCommand{Syntax: strings.Join(words, " ") + " ...", Description: current.help})
	}

	for _, child := range current.children {
		commands = child.reference(commands, words, keywordHelp)
	}

	return commands
}

// referencePipes lists the output filters.
func referencePipes() []ReferenceCommand {
	entries := pipeHelp("")
	commands := make([]ReferenceCommand, 0, len(entries))

	for _, entry := range entries {
		commands = append(commands, ReferenceCommand{Syntax: "| " + entry.Text, Description: entry.Description})
	}

	return commands
}
