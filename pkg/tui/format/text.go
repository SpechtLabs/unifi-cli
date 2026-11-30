package format

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// Width returns the number of terminal cells text occupies, ignoring
// styling and counting wide characters as two.
func Width(text string) int {
	return ansi.StringWidth(text)
}

// Truncate shortens text to at most width cells, ending it with ellipsis
// when something was cut. Styling inside text is preserved. A width of zero
// or less yields the empty string.
func Truncate(text string, width int, ellipsis string) string {
	if width <= 0 {
		return ""
	}

	if ansi.StringWidth(text) <= width {
		return text
	}

	if ansi.StringWidth(ellipsis) > width {
		ellipsis = ""
	}

	return ansi.Truncate(text, width, ellipsis)
}

// PadRight appends spaces until text is width cells wide. Text that is
// already wider is returned unchanged.
func PadRight(text string, width int) string {
	return text + spaces(width-ansi.StringWidth(text))
}

// PadLeft prepends spaces until text is width cells wide. Text that is
// already wider is returned unchanged.
func PadLeft(text string, width int) string {
	return spaces(width-ansi.StringWidth(text)) + text
}

// Center pads text on both sides until it is width cells wide, putting the
// odd cell on the right.
func Center(text string, width int) string {
	missing := width - ansi.StringWidth(text)
	if missing <= 0 {
		return text
	}

	return spaces(missing/2) + text + spaces(missing-missing/2)
}

// Fit makes text exactly width cells wide: truncated with ellipsis when it
// is longer, padded with spaces on the right when it is shorter.
func Fit(text string, width int, ellipsis string) string {
	return PadRight(Truncate(text, width, ellipsis), width)
}

// FitLeft is Fit for right-aligned text: the padding goes on the left.
func FitLeft(text string, width int, ellipsis string) string {
	return PadLeft(Truncate(text, width, ellipsis), width)
}

// Clamp truncates every line of a rendered block to at most width cells. A
// width of zero or less means unlimited. Components pass their output
// through it so a rendering never exceeds the width it was given.
func Clamp(block string, width int, ellipsis string) string {
	if width <= 0 {
		return block
	}

	lines := strings.Split(block, "\n")
	for index, line := range lines {
		lines[index] = Truncate(line, width, ellipsis)
	}

	return strings.Join(lines, "\n")
}

// BlockWidth returns the width of the widest line of a rendered block.
func BlockWidth(block string) int {
	widest := 0
	for line := range strings.SplitSeq(block, "\n") {
		widest = max(widest, ansi.StringWidth(line))
	}

	return widest
}

// Wrap breaks text into lines of at most width cells at word boundaries,
// breaking words longer than a line. A width of zero or less returns the
// text's own lines.
func Wrap(text string, width int) []string {
	if width <= 0 {
		return strings.Split(text, "\n")
	}

	return strings.Split(ansi.Wrap(text, width, ""), "\n")
}

// spanMark delimits a span of inline code, as in "run `unifi login`".
const spanMark = "`"

// WrapWords breaks text into lines at word boundaries like Wrap, but never
// inside a word: a path, a flag or a URL stays in one piece so it can be
// copied. A word longer than a line gets a line of its own and overflows it,
// which is better than a broken path. A span of inline code between
// backticks is kept on one line as long as it fits one. A width of zero or
// less returns the text's own lines.
func WrapWords(text string, width int) []string {
	if width <= 0 {
		return strings.Split(text, "\n")
	}

	lines := []string{}

	for paragraph := range strings.SplitSeq(text, "\n") {
		lines = append(lines, wrapParagraph(paragraph, width)...)
	}

	return lines
}

// wrapParagraph fills lines greedily with the unbreakable pieces of one
// paragraph.
func wrapParagraph(paragraph string, width int) []string {
	// A line that fits is left exactly as it is, so that text aligned with
	// runs of spaces, such as a list of commands and what they do, keeps its
	// columns.
	if ansi.StringWidth(paragraph) <= width {
		return []string{paragraph}
	}

	lines := []string{}
	line := ""

	for _, piece := range pieces(paragraph, width) {
		switch {
		case line == "":
			line = piece
		case ansi.StringWidth(line)+1+ansi.StringWidth(piece) <= width:
			line += " " + piece
		default:
			lines = append(lines, line)
			line = piece
		}
	}

	return append(lines, line)
}

// pieces splits a paragraph into what must stay on one line: its words, and
// its spans of inline code where they fit a line.
func pieces(paragraph string, width int) []string {
	words := strings.Fields(paragraph)
	joined := make([]string, 0, len(words))

	for index := 0; index < len(words); index++ {
		end := spanEnd(words, index)
		span := strings.Join(words[index:end+1], " ")

		if end > index && ansi.StringWidth(span) <= width {
			joined = append(joined, span)
			index = end

			continue
		}

		joined = append(joined, unbreakable(words[index], width)...)
	}

	return joined
}

// unbreakable returns a word as one piece. The exception is a word of wide
// characters that does not fit a line: scripts written without spaces, such
// as Japanese, may break anywhere.
func unbreakable(word string, width int) []string {
	cells := ansi.StringWidth(word)
	if cells <= width || cells == utf8.RuneCountInString(ansi.Strip(word)) {
		return []string{word}
	}

	return strings.Split(ansi.Wrap(word, width, ""), "\n")
}

// spanEnd returns the index of the word that closes the span of inline code
// the word at start opens, or start when it opens none.
func spanEnd(words []string, start int) int {
	if strings.Count(words[start], spanMark)%2 == 0 {
		return start
	}

	for end := start + 1; end < len(words); end++ {
		if strings.Count(words[end], spanMark)%2 == 1 {
			return end
		}
	}

	return start
}

// spaces returns count spaces, or the empty string for a count of zero or
// less.
func spaces(count int) string {
	if count <= 0 {
		return ""
	}

	return strings.Repeat(" ", count)
}

// Plain removes styling from a rendered block and the spaces at the end of
// its lines. A view that paints a background pads every line to its width;
// written to a file or a pipe, where the styling is gone, that padding is
// only trailing whitespace.
func Plain(block string) string {
	lines := strings.Split(ansi.Strip(block), "\n")
	for index, line := range lines {
		lines[index] = strings.TrimRight(line, " ")
	}

	return strings.Join(lines, "\n")
}
