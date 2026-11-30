package shell

import "testing"

func TestEditor(t *testing.T) {
	cases := []struct {
		name   string
		start  string
		cursor int
		action func(line *editor)
		want   string
		at     int
	}{
		{name: "insert at the end", start: "show", cursor: 4, action: func(line *editor) { line.insert(" x") }, want: "show x", at: 6},
		{name: "insert in the middle", start: "shw", cursor: 2, action: func(line *editor) { line.insert("o") }, want: "show", at: 3},
		{name: "insert turns line breaks into blanks", start: "", cursor: 0, action: func(line *editor) { line.insert("a\r\nb\tc") }, want: "a b c", at: 5},
		{name: "insert multi-byte text", start: "ab", cursor: 1, action: func(line *editor) { line.insert("ü→") }, want: "aü→b", at: 3},
		{name: "left", start: "abc", cursor: 2, action: func(line *editor) { line.left() }, want: "abc", at: 1},
		{name: "left at the start", start: "abc", cursor: 0, action: func(line *editor) { line.left() }, want: "abc", at: 0},
		{name: "right", start: "abc", cursor: 1, action: func(line *editor) { line.right() }, want: "abc", at: 2},
		{name: "right at the end", start: "abc", cursor: 3, action: func(line *editor) { line.right() }, want: "abc", at: 3},
		{name: "home", start: "abc", cursor: 2, action: func(line *editor) { line.home() }, want: "abc", at: 0},
		{name: "end", start: "abc", cursor: 1, action: func(line *editor) { line.end() }, want: "abc", at: 3},
		{name: "word left from the end", start: "show int Core", cursor: 13, action: func(line *editor) { line.wordLeft() }, want: "show int Core", at: 9},
		{name: "word left over blanks", start: "show   int", cursor: 7, action: func(line *editor) { line.wordLeft() }, want: "show   int", at: 0},
		{name: "word left at the start", start: "show", cursor: 0, action: func(line *editor) { line.wordLeft() }, want: "show", at: 0},
		{name: "word right", start: "show int Core", cursor: 0, action: func(line *editor) { line.wordRight() }, want: "show int Core", at: 4},
		{name: "word right over blanks", start: "show   int", cursor: 4, action: func(line *editor) { line.wordRight() }, want: "show   int", at: 10},
		{name: "backspace", start: "show", cursor: 4, action: func(line *editor) { line.backspace() }, want: "sho", at: 3},
		{name: "backspace in the middle", start: "show", cursor: 2, action: func(line *editor) { line.backspace() }, want: "sow", at: 1},
		{name: "backspace at the start", start: "show", cursor: 0, action: func(line *editor) { line.backspace() }, want: "show", at: 0},
		{name: "delete forward", start: "show", cursor: 1, action: func(line *editor) { line.deleteForward() }, want: "sow", at: 1},
		{name: "delete forward at the end", start: "show", cursor: 4, action: func(line *editor) { line.deleteForward() }, want: "show", at: 4},
		{name: "delete word", start: "show interfaces", cursor: 15, action: func(line *editor) { line.deleteWord() }, want: "show ", at: 5},
		{name: "delete word with trailing blanks", start: "show int  ", cursor: 10, action: func(line *editor) { line.deleteWord() }, want: "show ", at: 5},
		{name: "delete word in the middle", start: "show int Core", cursor: 8, action: func(line *editor) { line.deleteWord() }, want: "show  Core", at: 5},
		{name: "kill to start", start: "show int", cursor: 5, action: func(line *editor) { line.killToStart() }, want: "int", at: 0},
		{name: "kill to end", start: "show int", cursor: 4, action: func(line *editor) { line.killToEnd() }, want: "show", at: 4},
		{name: "replace before the cursor", start: "sh int Co NAS", cursor: 9, action: func(line *editor) { line.replaceBefore(7, `"Core Switch" `) }, want: `sh int "Core Switch"  NAS`, at: 21},
		{name: "replace with a byte offset after multi-byte text", start: "dé ab", cursor: 5, action: func(line *editor) { line.replaceBefore(4, "xyz") }, want: "dé xyz", at: 6},
		{name: "clear", start: "show", cursor: 2, action: func(line *editor) { line.clear() }, want: "", at: 0},
		{name: "set", start: "show", cursor: 2, action: func(line *editor) { line.set("conf t") }, want: "conf t", at: 6},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			line := &editor{runes: []rune(tc.start), cursor: tc.cursor}
			tc.action(line)

			if line.text() != tc.want || line.cursor != tc.at {
				t.Errorf("line = %q with the cursor at %d, want %q at %d", line.text(), line.cursor, tc.want, tc.at)
			}

			if line.empty() != (tc.want == "") {
				t.Errorf("empty() = %v for %q", line.empty(), line.text())
			}
		})
	}
}

func TestEditorOffset(t *testing.T) {
	line := &editor{}
	line.set("dé x")
	line.left()

	if line.before() != "dé " || line.offset() != 4 {
		t.Errorf("before = %q, offset = %d; the offset counts bytes", line.before(), line.offset())
	}
}

func TestQuoted(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{text: "", want: false},
		{text: "show ", want: false},
		{text: `description "why`, want: true},
		{text: `description "why" `, want: false},
		{text: `description 'why`, want: true},
		{text: `description 'it"s' `, want: false},
		{text: `description "a \" b`, want: true},
		{text: `description "a \" b" `, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			if got := quoted(tc.text); got != tc.want {
				t.Errorf("quoted(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}
