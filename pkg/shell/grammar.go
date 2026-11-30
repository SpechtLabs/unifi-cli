package shell

import (
	"context"
	"strings"
)

// source names where the candidates of an argument come from.
type source string

// The candidate sources of arguments.
const (
	sourceNone     source = ""
	sourceDevices  source = "devices"
	sourcePorts    source = "ports"
	sourceClients  source = "clients"
	sourceNetworks source = "networks"
	sourceWifi     source = "wifi"
	sourceProfiles source = "profiles"
	sourceSites    source = "sites"
	sourceKinds    source = "kinds"
	sourceObjects  source = "objects"
	sourcePaths    source = "paths"
)

// handler runs a command that talks to the controller. It receives the
// shell and the values of the arguments on the line.
type handler func(shell *Shell, ctx context.Context, args arguments) outcome

// localHandler runs a command that only touches the shell's own state.
type localHandler func(shell *Shell, args arguments) outcome

// node is one word of the command grammar: a keyword, or an argument when
// word is empty. The grammar is a tree of nodes; parsing, help, completion
// and the command reference all walk it.
type node struct {
	// word is the keyword. Any unambiguous abbreviation of it matches.
	word string

	// name is the name of an argument, shown as "<name>" and used as the
	// key of its value.
	name string

	// help explains the word in "?" listings.
	help string

	// summary describes the command that ends at this node, for the command
	// reference. It defaults to the help of the last keyword.
	summary string

	// source names the candidates of an argument.
	source source

	// rest makes an argument take every remaining word of the line.
	rest bool

	// verbatim makes a rest argument take the rest of the line as typed,
	// quotes included, instead of its words joined by blanks.
	verbatim bool

	// priority breaks ties between keywords an abbreviation matches: the
	// single keyword with the highest priority wins.
	priority int

	// link marks a keyword whose children belong to another mode's
	// grammar, which the command reference does not repeat.
	link bool

	// children are the words that can follow.
	children []*node

	// run is the command that ends at this node. It and local are both nil
	// when more words are required.
	run handler

	// local is the command that ends at this node when it needs no
	// controller.
	local localHandler
}

// keyword returns a keyword node.
func keyword(word, help string, children ...*node) *node {
	return &node{word: word, help: help, children: children}
}

// argument returns an argument node.
func argument(name, help string, from source, children ...*node) *node {
	return &node{name: name, help: help, source: from, children: children}
}

// remainder returns an argument node that takes the rest of the line.
func remainder(name, help string) *node {
	return &node{name: name, help: help, rest: true}
}

// expression returns an argument node that takes the rest of the line as
// typed, for a filter expression whose quotes carry meaning. An expression
// written as one quoted word, which it has to be when it holds `|` or `>`,
// is that word without its outer quotes.
func expression(name, help string) *node {
	return &node{name: name, help: help, rest: true, verbatim: true}
}

// does makes the command end at the node.
func (current *node) does(run handler, summary string) *node {
	current.run = run
	current.summary = summary

	return current
}

// stages makes a command that only touches the shell's state end at the
// node.
func (current *node) stages(local localHandler, summary string) *node {
	current.local = local
	current.summary = summary

	return current
}

// complete reports whether a command ends at the node.
func (current *node) complete() bool {
	return current.run != nil || current.local != nil
}

// execute runs the command that ends at the node.
func (current *node) execute(ctx context.Context, shell *Shell, args arguments) outcome {
	if current.local != nil {
		return current.local(shell, args)
	}

	return current.run(shell, ctx, args)
}

// first gives the keyword precedence over others an abbreviation matches.
func (current *node) first() *node {
	current.priority = 1

	return current
}

// linked marks the keyword as a door into another mode's grammar.
func (current *node) linked() *node {
	current.link = true

	return current
}

// display returns the node as it appears in help and syntax lines.
func (current *node) display() string {
	if current.word != "" {
		return current.word
	}

	if current.rest {
		return "<" + current.name + "...>"
	}

	return "<" + current.name + ">"
}

// arguments holds the argument values of a parsed line.
type arguments struct {
	values map[string]string
	quoted map[string]bool
}

// get returns the value of an argument, "" when it was not given.
func (args arguments) get(name string) string {
	return args.values[name]
}

// has reports whether an argument was given.
func (args arguments) has(name string) bool {
	_, given := args.values[name]

	return given
}

// lookup returns the candidate names of a source, given the arguments
// parsed so far.
type lookup func(from source, args arguments) []string

// parsed is the result of walking a line through the grammar.
type parsed struct {
	// path lists the matched nodes.
	path []*node

	// args holds the argument values.
	args arguments

	// level lists the nodes that can follow the consumed words.
	level []*node

	// consumed is the number of words that matched.
	consumed int

	// fault is the syntax error at the first word that did not match.
	fault *SyntaxError
}

// last returns the last matched node, nil when nothing matched.
func (result parsed) last() *node {
	if len(result.path) == 0 {
		return nil
	}

	return result.path[len(result.path)-1]
}

// runnable reports whether the walked words form a complete command.
func (result parsed) runnable() bool {
	return result.fault == nil && result.last() != nil && result.last().complete()
}

// walk matches tokens against a level of the grammar, word by word.
func walk(level []*node, line string, tokens []token, names lookup) parsed {
	result := parsed{
		level: level,
		args:  arguments{values: map[string]string{}, quoted: map[string]bool{}},
	}

	for result.consumed < len(tokens) {
		current := tokens[result.consumed]

		matched, candidates := match(result.level, current)
		if matched == nil {
			result.fault = faultAt(result.level, line, current, candidates)
			return result
		}

		width := 1
		if matched.word == "" {
			width = matched.span(tokens[result.consumed:], names, result.args)
			result.args.values[matched.name] = matched.value(line, tokens[result.consumed:result.consumed+width])
			result.args.quoted[matched.name] = current.quoted
		}

		result.path = append(result.path, matched)
		result.level = matched.children
		result.consumed += width
	}

	return result
}

// value returns what an argument's tokens hold: their words joined by
// blanks, or for a verbatim argument the line from the first to the last.
func (matched *node) value(line string, tokens []token) string {
	if !matched.verbatim {
		return joinTokens(tokens)
	}

	typed := line[tokens[0].start:tokens[len(tokens)-1].end]
	if len(tokens) == 1 && wrapped(typed) {
		return tokens[0].text
	}

	return typed
}

// wrapped reports whether a word is written entirely inside one pair of
// quotes, as in 'a || b', not merely with quotes inside it, as in a("b").
func wrapped(word string) bool {
	if len(word) < 2 || (word[0] != '\'' && word[0] != '"') || word[len(word)-1] != word[0] {
		return false
	}

	return !strings.ContainsRune(word[1:len(word)-1], rune(word[0]))
}

// match picks the node of a level a token names. Keywords win over
// arguments; a quoted token is never a keyword. When an abbreviation
// matches several keywords, it returns nil and their names.
func match(level []*node, current token) (*node, []string) {
	if !current.quoted {
		keywords := matchKeywords(level, current.text)

		if len(keywords) == 1 {
			return keywords[0], nil
		}

		if len(keywords) > 1 {
			names := make([]string, 0, len(keywords))
			for _, candidate := range keywords {
				names = append(names, candidate.word)
			}

			return nil, names
		}
	}

	for _, candidate := range level {
		if candidate.word == "" {
			return candidate, nil
		}
	}

	return nil, nil
}

// matchKeywords returns the keywords of a level a word abbreviates: the
// exact match alone when there is one, else the keyword with the highest
// priority when it is unique, else every keyword the word is a prefix of.
func matchKeywords(level []*node, word string) []*node {
	wanted := strings.ToLower(word)
	if wanted == "" {
		return nil
	}

	matches := []*node{}
	highest := 0

	for _, candidate := range level {
		if candidate.word == "" || !strings.HasPrefix(candidate.word, wanted) {
			continue
		}

		if candidate.word == wanted {
			return []*node{candidate}
		}

		matches = append(matches, candidate)
		highest = max(highest, candidate.priority)
	}

	preferred := []*node{}

	for _, candidate := range matches {
		if candidate.priority == highest {
			preferred = append(preferred, candidate)
		}
	}

	if len(preferred) == 1 {
		return preferred
	}

	return matches
}

// span returns how many tokens an argument takes. An argument takes one
// word, the rest of the line when it is a remainder, or as many unquoted
// words as together spell (the beginning of) one of its candidates, so that
// names with blanks need no quotes.
func (matched *node) span(tokens []token, names lookup, args arguments) int {
	if matched.rest {
		return len(tokens)
	}

	if matched.source == sourceNone || names == nil || len(tokens) < 2 || tokens[0].quoted {
		return 1
	}

	candidates := names(matched.source, args)

	for width := len(tokens); width >= 2; width-- {
		if anyQuoted(tokens[:width]) {
			continue
		}

		joined := strings.ToLower(joinTokens(tokens[:width]))
		if hasPrefixFold(candidates, joined) {
			return width
		}
	}

	return 1
}

// anyQuoted reports whether one of the tokens was written in quotes.
func anyQuoted(tokens []token) bool {
	for _, current := range tokens {
		if current.quoted {
			return true
		}
	}

	return false
}

// hasPrefixFold reports whether one of the names starts with the lowercase
// prefix, ignoring case.
func hasPrefixFold(names []string, prefix string) bool {
	for _, name := range names {
		if strings.HasPrefix(strings.ToLower(name), prefix) {
			return true
		}
	}

	return false
}

// faultAt builds the syntax error for a token that matched nothing.
func faultAt(level []*node, line string, current token, ambiguous []string) *SyntaxError {
	if len(ambiguous) > 0 {
		return &SyntaxError{
			Kind: SyntaxAmbiguous, Line: line, Position: current.start, Word: current.text, Candidates: ambiguous,
		}
	}

	return &SyntaxError{
		Kind: SyntaxInvalid, Line: line, Position: current.start, Word: current.text,
		Suggestion: closest(current.text, keywordsOf(level)),
	}
}

// incomplete builds the syntax error for a line that ends too early.
func incomplete(level []*node, line string) *SyntaxError {
	candidates := make([]string, 0, len(level))
	for _, candidate := range level {
		candidates = append(candidates, candidate.display())
	}

	return &SyntaxError{Kind: SyntaxIncomplete, Line: line, Position: len(line), Candidates: candidates}
}

// keywordsOf lists the keywords of a level.
func keywordsOf(level []*node) []string {
	words := make([]string, 0, len(level))

	for _, candidate := range level {
		if candidate.word != "" {
			words = append(words, candidate.word)
		}
	}

	return words
}
