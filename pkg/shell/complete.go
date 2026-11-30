package shell

import (
	"sort"
	"strings"
)

// Candidate is one way to complete the word at the cursor.
type Candidate struct {
	// Text is the completed word as it must be typed, quoted when needed.
	Text string

	// Description explains the candidate.
	Description string
}

// cursorContext is the line up to the cursor, split for completion and
// help.
type cursorContext struct {
	// text is the line up to the cursor.
	text string

	// done are the complete words of the command before the cursor.
	done []token

	// partial is the word the cursor is in; its text is empty when the
	// cursor follows a blank.
	partial token

	// pipe reports whether the cursor is in an output filter.
	pipe bool

	// first reports whether the partial word is the first of its filter.
	first bool
}

// contextAt splits the line up to the cursor.
func contextAt(line string, cursor int) cursorContext {
	text := line[:max(0, min(cursor, len(line)))]
	segments := tokenize(text)
	last := segments[len(segments)-1]

	result := cursorContext{
		text:    text,
		done:    last.tokens,
		partial: token{start: len(text), end: len(text)},
		pipe:    len(segments) > 1,
	}

	if count := len(last.tokens); count > 0 && last.tokens[count-1].end == len(text) {
		result.done = last.tokens[:count-1]
		result.partial = last.tokens[count-1]
	}

	result.first = len(result.done) == 0

	return result
}

// Complete returns the candidates for the word at the cursor and the byte
// offset from which a candidate replaces the line up to the cursor. It
// answers from the grammar and from cached names only, so it never waits
// for the network.
func (shell *Shell) Complete(line string, cursor int) ([]Candidate, int) {
	if shell.pending != nil {
		return nil, cursor
	}

	current := contextAt(line, cursor)

	if current.pipe {
		return completePipe(current), current.partial.start
	}

	level := shell.grammar.levelFor(shell.top())

	if candidates, from := shell.completeSpanning(level, current); len(candidates) > 0 {
		return candidates, from
	}

	result := walk(level, current.text, current.done, shell.cachedNames)
	if result.fault != nil {
		return nil, current.partial.start
	}

	return shell.candidatesAt(result, current.partial), current.partial.start
}

// completePipe completes the name of an output filter.
func completePipe(current cursorContext) []Candidate {
	if !current.first {
		return nil
	}

	candidates := []Candidate{}

	for _, word := range pipeWords() {
		if strings.HasPrefix(string(word.kind), strings.ToLower(current.partial.text)) {
			candidates = append(candidates, Candidate{Text: string(word.kind), Description: word.help})
		}
	}

	return candidates
}

// candidatesAt lists what can complete a partial word at a position of the
// grammar: the keywords first, in grammar order, then the names of the
// arguments, sorted.
func (shell *Shell) candidatesAt(result parsed, partial token) []Candidate {
	candidates := []Candidate{}
	wanted := strings.ToLower(partial.text)

	for _, next := range result.level {
		if next.word == "" || partial.quoted || !strings.HasPrefix(next.word, wanted) {
			continue
		}

		candidates = append(candidates, Candidate{Text: next.word, Description: next.help})
	}

	return append(candidates, shell.namesAt(result, wanted)...)
}

// nameCandidates returns the names starting with a lowercase prefix as
// sorted candidates.
func nameCandidates(names []string, prefix, description string) []Candidate {
	matching := []string{}

	for _, name := range names {
		if strings.HasPrefix(strings.ToLower(name), prefix) {
			matching = append(matching, name)
		}
	}

	sort.Strings(matching)

	candidates := make([]Candidate, 0, len(matching))
	for _, name := range matching {
		candidates = append(candidates, Candidate{Text: quoteWord(name), Description: description})
	}

	return candidates
}

// completeSpanning completes a name with blanks that is being typed without
// quotes: when the last words before the cursor together begin a known
// name, the candidates replace all of them.
func (shell *Shell) completeSpanning(level []*node, current cursorContext) ([]Candidate, int) {
	if current.partial.text == "" || current.partial.quoted || len(current.done) == 0 {
		return nil, 0
	}

	for start := range current.done {
		if anyQuoted(current.done[start:]) {
			continue
		}

		result := walk(level, current.text, current.done[:start], shell.cachedNames)
		if result.fault != nil || result.consumed != start {
			continue
		}

		joined := strings.ToLower(joinTokens(append(append([]token{}, current.done[start:]...), current.partial)))

		if candidates := shell.namesAt(result, joined); len(candidates) > 0 {
			return candidates, current.done[start].start
		}
	}

	return nil, 0
}

// namesAt returns the known names of the arguments at a position of the
// grammar that start with a lowercase prefix.
func (shell *Shell) namesAt(result parsed, prefix string) []Candidate {
	candidates := []Candidate{}

	for _, next := range result.level {
		if next.word != "" || next.source == sourceNone {
			continue
		}

		candidates = append(candidates, nameCandidates(shell.cachedNames(next.source, result.args), prefix, next.help)...)
	}

	return candidates
}
