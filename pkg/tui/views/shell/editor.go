package shell

import (
	"strings"
	"unicode"
)

// editor is the line editor of the shell: a line of text and a cursor,
// with the movements and deletions of a readline.
type editor struct {
	runes  []rune
	cursor int
}

// text returns the line.
func (line *editor) text() string {
	return string(line.runes)
}

// before returns the line up to the cursor.
func (line *editor) before() string {
	return string(line.runes[:line.cursor])
}

// offset returns the cursor as a byte offset into the line.
func (line *editor) offset() int {
	return len(line.before())
}

// empty reports whether the line holds no text.
func (line *editor) empty() bool {
	return len(line.runes) == 0
}

// set replaces the line and puts the cursor at its end.
func (line *editor) set(text string) {
	line.runes = []rune(text)
	line.cursor = len(line.runes)
}

// clear empties the line.
func (line *editor) clear() {
	line.set("")
}

// insert adds text at the cursor. Line breaks and tabs become blanks.
func (line *editor) insert(text string) {
	cleaned := []rune(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ").Replace(text))

	updated := make([]rune, 0, len(line.runes)+len(cleaned))
	updated = append(updated, line.runes[:line.cursor]...)
	updated = append(updated, cleaned...)
	updated = append(updated, line.runes[line.cursor:]...)

	line.runes = updated
	line.cursor += len(cleaned)
}

// replaceBefore replaces the text between a byte offset and the cursor.
func (line *editor) replaceBefore(fromByte int, text string) {
	before := line.before()
	fromByte = max(0, min(fromByte, len(before)))

	head := []rune(before[:fromByte] + text)
	tail := line.runes[line.cursor:]

	line.runes = append(append([]rune{}, head...), tail...)
	line.cursor = len(head)
}

// left moves the cursor one character to the left.
func (line *editor) left() {
	line.cursor = max(0, line.cursor-1)
}

// right moves the cursor one character to the right.
func (line *editor) right() {
	line.cursor = min(len(line.runes), line.cursor+1)
}

// home moves the cursor to the start of the line.
func (line *editor) home() {
	line.cursor = 0
}

// end moves the cursor to the end of the line.
func (line *editor) end() {
	line.cursor = len(line.runes)
}

// wordStart returns the position of the start of the word before the
// cursor.
func (line *editor) wordStart() int {
	position := line.cursor

	for position > 0 && unicode.IsSpace(line.runes[position-1]) {
		position--
	}

	for position > 0 && !unicode.IsSpace(line.runes[position-1]) {
		position--
	}

	return position
}

// wordEnd returns the position after the word at or after the cursor.
func (line *editor) wordEnd() int {
	position := line.cursor

	for position < len(line.runes) && unicode.IsSpace(line.runes[position]) {
		position++
	}

	for position < len(line.runes) && !unicode.IsSpace(line.runes[position]) {
		position++
	}

	return position
}

// wordLeft moves the cursor to the start of the previous word.
func (line *editor) wordLeft() {
	line.cursor = line.wordStart()
}

// wordRight moves the cursor behind the next word.
func (line *editor) wordRight() {
	line.cursor = line.wordEnd()
}

// remove deletes the characters between two positions and puts the cursor
// at the first.
func (line *editor) remove(from, to int) {
	line.runes = append(append([]rune{}, line.runes[:from]...), line.runes[to:]...)
	line.cursor = from
}

// backspace deletes the character before the cursor.
func (line *editor) backspace() {
	if line.cursor > 0 {
		line.remove(line.cursor-1, line.cursor)
	}
}

// deleteForward deletes the character at the cursor.
func (line *editor) deleteForward() {
	if line.cursor < len(line.runes) {
		line.remove(line.cursor, line.cursor+1)
	}
}

// deleteWord deletes the word before the cursor.
func (line *editor) deleteWord() {
	line.remove(line.wordStart(), line.cursor)
}

// killToStart deletes everything before the cursor.
func (line *editor) killToStart() {
	line.remove(0, line.cursor)
}

// killToEnd deletes everything from the cursor on.
func (line *editor) killToEnd() {
	line.remove(line.cursor, len(line.runes))
}
