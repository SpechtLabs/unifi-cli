package shell

import (
	"reflect"
	"testing"
)

func TestTokenize(t *testing.T) {
	type word struct {
		text   string
		start  int
		end    int
		quoted bool
		open   bool
	}

	cases := []struct {
		name string
		line string
		want [][]word
	}{
		{name: "empty line", line: "", want: [][]word{nil}},
		{name: "only blanks", line: "   ", want: [][]word{nil}},
		{
			name: "plain words with offsets",
			line: "show  devices",
			want: [][]word{{{text: "show", start: 0, end: 4}, {text: "devices", start: 6, end: 13}}},
		},
		{
			name: "double quotes keep blanks",
			line: `interface "Core Switch" NAS`,
			want: [][]word{{
				{text: "interface", start: 0, end: 9},
				{text: "Core Switch", start: 10, end: 23, quoted: true},
				{text: "NAS", start: 24, end: 27},
			}},
		},
		{
			name: "single quotes keep blanks and double quotes",
			line: `description 'the "big" one'`,
			want: [][]word{{{text: "description", start: 0, end: 11}, {text: `the "big" one`, start: 12, end: 27, quoted: true}}},
		},
		{
			name: "backslash escapes inside double quotes",
			line: `name "a \"b\" c"`,
			want: [][]word{{{text: "name", start: 0, end: 4}, {text: `a "b" c`, start: 5, end: 16, quoted: true}}},
		},
		{
			name: "an empty quoted word is a word",
			line: `set path ""`,
			want: [][]word{{{text: "set", start: 0, end: 3}, {text: "path", start: 4, end: 8}, {text: "", start: 9, end: 11, quoted: true}}},
		},
		{
			name: "an open quote is flagged",
			line: `interface "Core Sw`,
			want: [][]word{{{text: "interface", start: 0, end: 9}, {text: "Core Sw", start: 10, end: 18, quoted: true, open: true}}},
		},
		{
			name: "pipes split segments",
			line: "show clients | include nas | count",
			want: [][]word{
				{{text: "show", start: 0, end: 4}, {text: "clients", start: 5, end: 12}},
				{{text: "include", start: 15, end: 22}, {text: "nas", start: 23, end: 26}},
				{{text: "count", start: 29, end: 34}},
			},
		},
		{
			name: "a pipe inside quotes is text",
			line: `description "a|b"`,
			want: [][]word{{{text: "description", start: 0, end: 11}, {text: "a|b", start: 12, end: 17, quoted: true}}},
		},
		{
			name: "a pipe without blanks still splits",
			line: "show clients|count",
			want: [][]word{
				{{text: "show", start: 0, end: 4}, {text: "clients", start: 5, end: 12}},
				{{text: "count", start: 13, end: 18}},
			},
		},
		{
			name: "a trailing pipe leaves an empty segment",
			line: "show clients |",
			want: [][]word{{{text: "show", start: 0, end: 4}, {text: "clients", start: 5, end: 12}}, nil},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			segments := tokenize(tc.line)

			got := make([][]word, 0, len(segments))

			for _, current := range segments {
				var words []word
				for _, item := range current.tokens {
					words = append(words, word(item))
				}

				got = append(got, words)
			}

			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("tokenize(%q)\n got: %+v\nwant: %+v", tc.line, got, tc.want)
			}
		})
	}
}

func TestQuoteWord(t *testing.T) {
	cases := []struct {
		name string
		word string
		want string
	}{
		{name: "plain word", word: "NAS", want: "NAS"},
		{name: "blanks need quotes", word: "Core Switch", want: `"Core Switch"`},
		{name: "empty word", word: "", want: `""`},
		{name: "question mark", word: "why?", want: `"why?"`},
		{name: "pipe", word: "a|b", want: `"a|b"`},
		{name: "double quote is escaped", word: `the "big" one`, want: `"the \"big\" one"`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := quoteWord(tc.word)
			if got != tc.want {
				t.Fatalf("quoteWord(%q) = %s, want %s", tc.word, got, tc.want)
			}

			segments := tokenize(got)
			if len(segments) != 1 || len(segments[0].tokens) != 1 || segments[0].tokens[0].text != tc.word {
				t.Errorf("quoteWord(%q) = %s does not read back as one word: %+v", tc.word, got, segments)
			}
		})
	}
}
