package format_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

func TestEditDistance(t *testing.T) {
	t.Parallel()

	cases := []struct {
		from, to string
		want     int
	}{
		{from: "", to: "", want: 0},
		{from: "", to: "abc", want: 3},
		{from: "abc", to: "", want: 3},
		{from: "limit", to: "limit", want: 0},
		{from: "limt", to: "limit", want: 1},
		{from: "lmiit", to: "limit", want: 2},
		{from: "kitten", to: "sitting", want: 3},
		{from: "Limit", to: "limit", want: 1},
		{from: "häuser", to: "hauser", want: 1},
	}

	for _, tc := range cases {
		t.Run(tc.from+"→"+tc.to, func(t *testing.T) {
			t.Parallel()

			if got := format.EditDistance(tc.from, tc.to); got != tc.want {
				t.Errorf("EditDistance(%q, %q) = %d, want %d", tc.from, tc.to, got, tc.want)
			}

			if back := format.EditDistance(tc.to, tc.from); back != tc.want {
				t.Errorf("EditDistance(%q, %q) = %d, want the same %d", tc.to, tc.from, back, tc.want)
			}
		})
	}
}

func TestClosest(t *testing.T) {
	t.Parallel()

	flags := []string{"limit", "filter", "sort", "site", "context", "output"}

	cases := []struct {
		name       string
		word       string
		candidates []string
		distance   int
		want       string
	}{
		{name: "one slip", word: "limt", candidates: flags, distance: 2, want: "limit"},
		{name: "a transposition", word: "contxet", candidates: flags, distance: 2, want: "context"},
		{name: "case is ignored and the candidate's spelling is returned", word: "OUTPUT", candidates: flags, distance: 2, want: "output"},
		{name: "nothing close", word: "zzzzzz", candidates: flags, distance: 2, want: ""},
		{name: "too far for the limit", word: "kitten", candidates: []string{"sitting"}, distance: 2, want: ""},
		{name: "within a wider limit", word: "kitten", candidates: []string{"sitting"}, distance: 3, want: "sitting"},
		{name: "a tie goes to the alphabetically first", word: "sote", candidates: []string{"sort", "site"}, distance: 2, want: "site"},
		{name: "a tie does not depend on the order", word: "sote", candidates: []string{"site", "sort"}, distance: 2, want: "site"},
		{name: "the nearer one wins over the alphabetically first", word: "sorr", candidates: []string{"site", "sort"}, distance: 2, want: "sort"},
		{name: "an exact match", word: "sort", candidates: flags, distance: 2, want: "sort"},
		{name: "no candidates", word: "sort", distance: 2, want: ""},
		{name: "a limit of zero only takes an exact match", word: "sor", candidates: flags, distance: 0, want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, found := format.Closest(tc.word, tc.candidates, tc.distance)
			if got != tc.want || found != (tc.want != "") {
				t.Errorf("Closest(%q) = %q, %t; want %q", tc.word, got, found, tc.want)
			}
		})
	}
}
