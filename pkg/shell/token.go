package shell

import "strings"

// pipeSign separates a command from its output filters.
const pipeSign = '|'

// token is one word of a line.
type token struct {
	// text is the word without its quotes.
	text string

	// start and end are the byte offsets of the word inside the line,
	// including its quotes.
	start int
	end   int

	// quoted reports whether the word was written in quotes. A quoted word
	// is never a keyword's abbreviation of several words and never a number.
	quoted bool

	// open reports whether the closing quote is still missing.
	open bool
}

// segment is the part of a line between two pipe signs.
type segment struct {
	tokens []token

	// start is the byte offset where the segment begins.
	start int
}

// scanner splits a line into segments of tokens.
type scanner struct {
	line     string
	segments []segment
	current  segment
	word     strings.Builder
	inWord   bool
	quoted   bool
	quote    rune
	start    int
}

// tokenize splits a line into the command and its pipe segments. Words are
// separated by blanks; single and double quotes keep blanks inside a word,
// and a backslash inside double quotes escapes the next character.
func tokenize(line string) []segment {
	state := &scanner{line: line}
	escaped := false

	for offset, char := range line {
		switch {
		case escaped:
			state.word.WriteRune(char)

			escaped = false
		case state.quote != 0:
			escaped = state.inQuote(char)
		default:
			state.outside(offset, char)
		}
	}

	if state.inWord {
		state.flush(len(line), state.quote != 0)
	}

	state.segments = append(state.segments, state.current)

	return state.segments
}

// inQuote consumes one character inside quotes and reports whether it
// escapes the next one.
func (state *scanner) inQuote(char rune) bool {
	switch {
	case char == state.quote:
		state.quote = 0
	case char == '\\' && state.quote == '"':
		return true
	default:
		state.word.WriteRune(char)
	}

	return false
}

// outside consumes one character outside quotes.
func (state *scanner) outside(offset int, char rune) {
	switch char {
	case ' ', '\t':
		if state.inWord {
			state.flush(offset, false)
		}
	case pipeSign:
		if state.inWord {
			state.flush(offset, false)
		}

		state.segments = append(state.segments, state.current)
		state.current = segment{start: offset + 1}
	case '"', '\'':
		state.begin(offset)
		state.quote = char
		state.quoted = true
	default:
		state.begin(offset)
		state.word.WriteRune(char)
	}
}

// begin starts a word unless one is already running.
func (state *scanner) begin(offset int) {
	if state.inWord {
		return
	}

	state.inWord = true
	state.start = offset
}

// flush ends the running word at the given offset.
func (state *scanner) flush(end int, open bool) {
	state.current.tokens = append(state.current.tokens, token{
		text: state.word.String(), start: state.start, end: end, quoted: state.quoted, open: open,
	})

	state.word.Reset()
	state.inWord = false
	state.quoted = false
	state.quote = 0
}

// quoteWord returns a word the way it must be typed: in double quotes when
// it holds blanks or characters the shell interprets.
func quoteWord(word string) string {
	if word != "" && !strings.ContainsAny(word, " \t\"'|?\\") {
		return word
	}

	escaped := strings.ReplaceAll(word, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)

	return `"` + escaped + `"`
}

// joinTokens joins the texts of tokens with single blanks.
func joinTokens(tokens []token) string {
	words := make([]string, 0, len(tokens))
	for _, word := range tokens {
		words = append(words, word.text)
	}

	return strings.Join(words, " ")
}
