package format_test

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
)

func TestBytes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		count int64
		want  string
	}{
		{name: "zero", count: 0, want: "0 B"},
		{name: "bytes", count: 512, want: "512 B"},
		{name: "just below a kilobyte", count: 999, want: "999 B"},
		{name: "one kilobyte", count: 1000, want: "1 kB"},
		{name: "a kibibyte is a little more", count: 1024, want: "1 kB"},
		{name: "fractional kilobytes", count: 1500, want: "1.5 kB"},
		{name: "megabytes", count: 12_000_000, want: "12 MB"},
		{name: "fractional gigabytes", count: 1_200_000_000, want: "1.2 GB"},
		{name: "hundreds drop the decimal", count: 847_000_000_000, want: "847 GB"},
		{name: "rounding promotes the unit", count: 999_960, want: "1 MB"},
		{name: "terabytes", count: 1_840_000_000_000, want: "1.8 TB"},
		{name: "a tebibyte is 1.1 terabytes", count: 1 << 40, want: "1.1 TB"},
		{name: "negative", count: -2000, want: "-2 kB"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := format.Bytes(tc.count); got != tc.want {
				t.Errorf("Bytes(%d) = %q, want %q", tc.count, got, tc.want)
			}
		})
	}
}

func TestRate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		bps  int64
		want string
	}{
		{name: "zero", bps: 0, want: "0 bps"},
		{name: "bits", bps: 999, want: "999 bps"},
		{name: "kilobits", bps: 12_000, want: "12 kbps"},
		{name: "megabits", bps: 847_000_000, want: "847 Mbps"},
		{name: "fractional megabits", bps: 54_300_000, want: "54.3 Mbps"},
		{name: "gigabits", bps: 1_200_000_000, want: "1.2 Gbps"},
		{name: "rounding promotes the unit", bps: 999_960, want: "1 Mbps"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := format.Rate(tc.bps); got != tc.want {
				t.Errorf("Rate(%d) = %q, want %q", tc.bps, got, tc.want)
			}
		})
	}
}

func TestDuration(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		duration time.Duration
		want     string
	}{
		{name: "negative", duration: -time.Minute, want: "0s"},
		{name: "sub-second", duration: 300 * time.Millisecond, want: "0s"},
		{name: "seconds", duration: 45 * time.Second, want: "45s"},
		{name: "minutes drop seconds", duration: 12*time.Minute + 30*time.Second, want: "12m"},
		{name: "hours and minutes", duration: 4*time.Hour + 12*time.Minute, want: "4h 12m"},
		{name: "whole hours", duration: 2 * time.Hour, want: "2h"},
		{name: "days and hours", duration: 76 * time.Hour, want: "3d 4h"},
		{name: "whole days", duration: 48 * time.Hour, want: "2d"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := format.Duration(tc.duration); got != tc.want {
				t.Errorf("Duration(%v) = %q, want %q", tc.duration, got, tc.want)
			}
		})
	}
}

func TestSince(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.March, 14, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name   string
		moment time.Time
		want   string
	}{
		{name: "zero time", moment: time.Time{}, want: "never"},
		{name: "future", moment: now.Add(time.Minute), want: "just now"},
		{name: "a moment ago", moment: now.Add(-3 * time.Second), want: "just now"},
		{name: "seconds", moment: now.Add(-42 * time.Second), want: "42s ago"},
		{name: "minutes", moment: now.Add(-5 * time.Minute), want: "5m ago"},
		{name: "hours", moment: now.Add(-3*time.Hour - 20*time.Minute), want: "3h ago"},
		{name: "days", moment: now.Add(-49 * time.Hour), want: "2d ago"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := format.Since(now, tc.moment); got != tc.want {
				t.Errorf("Since = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPercent(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		percent float64
		want    string
	}{
		{name: "zero", percent: 0, want: "0%"},
		{name: "small fraction", percent: 2.54, want: "2.5%"},
		{name: "small whole", percent: 7, want: "7%"},
		{name: "rounds from ten", percent: 42.4, want: "42%"},
		{name: "full", percent: 100, want: "100%"},
		{name: "not a number", percent: math.NaN(), want: "-"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := format.Percent(tc.percent); got != tc.want {
				t.Errorf("Percent(%v) = %q, want %q", tc.percent, got, tc.want)
			}
		})
	}
}

func TestSpeed(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		mbps int
		want string
	}{
		{name: "unknown", mbps: 0, want: "-"},
		{name: "ethernet", mbps: 10, want: "10 Mbps"},
		{name: "fast ethernet", mbps: 100, want: "100 FE"},
		{name: "gigabit", mbps: 1000, want: "1 GbE"},
		{name: "multi-gigabit", mbps: 2500, want: "2.5 GbE"},
		{name: "ten gigabit", mbps: 10000, want: "10 GbE"},
		{name: "twenty-five gigabit", mbps: 25000, want: "25 GbE"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := format.Speed(tc.mbps); got != tc.want {
				t.Errorf("Speed(%d) = %q, want %q", tc.mbps, got, tc.want)
			}
		})
	}
}

func TestSmallFormatters(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		got  string
		want string
	}{
		{name: "signal", got: format.Signal(-54), want: "-54 dBm"},
		{name: "signal unknown", got: format.Signal(0), want: "-"},
		{name: "bool true", got: format.Bool(true), want: "yes"},
		{name: "bool false", got: format.Bool(false), want: "no"},
		{name: "count small", got: format.Count(847), want: "847"},
		{name: "count thousands", got: format.Count(12847), want: "12,847"},
		{name: "count millions", got: format.Count(1000000), want: "1,000,000"},
		{name: "count negative", got: format.Count(-1234), want: "-1,234"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if tc.got != tc.want {
				t.Errorf("got %q, want %q", tc.got, tc.want)
			}
		})
	}
}

func TestMAC(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		address string
		want    string
	}{
		{name: "already normal", address: "aa:bb:cc:dd:ee:ff", want: "aa:bb:cc:dd:ee:ff"},
		{name: "upper case", address: "AA:BB:CC:DD:EE:FF", want: "aa:bb:cc:dd:ee:ff"},
		{name: "dashes", address: "AA-BB-CC-DD-EE-FF", want: "aa:bb:cc:dd:ee:ff"},
		{name: "cisco dots", address: "aabb.ccdd.eeff", want: "aa:bb:cc:dd:ee:ff"},
		{name: "bare", address: " F09FC2AABBCC ", want: "f0:9f:c2:aa:bb:cc"},
		{name: "too short", address: "aa:bb:cc", want: "aa:bb:cc"},
		{name: "not hex", address: "living-room", want: "living-room"},
		{name: "empty", address: "", want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := format.MAC(tc.address); got != tc.want {
				t.Errorf("MAC(%q) = %q, want %q", tc.address, got, tc.want)
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		text     string
		width    int
		ellipsis string
		want     string
	}{
		{name: "fits", text: "switch", width: 10, ellipsis: "…", want: "switch"},
		{name: "exact", text: "switch", width: 6, ellipsis: "…", want: "switch"},
		{name: "cut", text: "Living Room", width: 7, ellipsis: "…", want: "Living…"},
		{name: "wide characters", text: "日本語のテキスト", width: 7, ellipsis: "…", want: "日本語…"},
		{name: "styled text keeps its styling", text: "\x1b[1mLiving Room\x1b[0m", width: 7, ellipsis: "…", want: "\x1b[1mLiving…\x1b[0m"},
		{name: "zero width", text: "switch", width: 0, ellipsis: "…", want: ""},
		{name: "negative width", text: "switch", width: -3, ellipsis: "…", want: ""},
		{name: "ellipsis wider than width", text: "switch", width: 2, ellipsis: "...", want: "sw"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := format.Truncate(tc.text, tc.width, tc.ellipsis)
			if got != tc.want {
				t.Errorf("Truncate(%q, %d) = %q, want %q", tc.text, tc.width, got, tc.want)
			}

			if format.Width(got) > max(tc.width, 0) {
				t.Errorf("Truncate(%q, %d) is %d cells wide", tc.text, tc.width, format.Width(got))
			}
		})
	}
}

func TestPadding(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		got  string
		want string
	}{
		{name: "pad right", got: format.PadRight("ab", 5), want: "ab   "},
		{name: "pad right too wide", got: format.PadRight("abcdef", 3), want: "abcdef"},
		{name: "pad left", got: format.PadLeft("ab", 5), want: "   ab"},
		{name: "pad wide characters", got: format.PadRight("日本", 6), want: "日本  "},
		{name: "center odd", got: format.Center("ab", 5), want: " ab  "},
		{name: "center too wide", got: format.Center("abcdef", 3), want: "abcdef"},
		{name: "fit pads", got: format.Fit("ab", 4, "…"), want: "ab  "},
		{name: "fit cuts", got: format.Fit("abcdef", 4, "…"), want: "abc…"},
		{name: "fit left pads", got: format.FitLeft("ab", 4, "…"), want: "  ab"},
		{name: "clamp", got: format.Clamp("abcdef\nab", 4, "…"), want: "abc…\nab"},
		{name: "clamp unlimited", got: format.Clamp("abcdef\nab", 0, "…"), want: "abcdef\nab"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if tc.got != tc.want {
				t.Errorf("got %q, want %q", tc.got, tc.want)
			}
		})
	}
}

func TestBlockWidth(t *testing.T) {
	t.Parallel()

	if got := format.BlockWidth("ab\n日本語\n\x1b[1mabcd\x1b[0m"); got != 6 {
		t.Errorf("BlockWidth = %d, want 6", got)
	}
}

func TestWrap(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		text  string
		width int
		want  []string
	}{
		{name: "fits", text: "check the url", width: 20, want: []string{"check the url"}},
		{name: "wraps at words", text: "check the controller url", width: 10, want: []string{"check the", "controller", "url"}},
		{name: "breaks long words", text: "abcdefghij", width: 4, want: []string{"abcd", "efgh", "ij"}},
		{name: "unlimited", text: "one\ntwo", width: 0, want: []string{"one", "two"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := format.Wrap(tc.text, tc.width); !slices.Equal(got, tc.want) {
				t.Errorf("Wrap(%q, %d) = %q, want %q", tc.text, tc.width, got, tc.want)
			}
		})
	}
}

func TestWrapWords(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		text  string
		width int
		want  []string
	}{
		{name: "fits", text: "check the url", width: 20, want: []string{"check the url"}},
		{name: "wraps at words", text: "check the controller url", width: 10, want: []string{"check the", "controller", "url"}},
		{name: "a flag is never broken", text: "pass --insecure-skip-tls-verify to skip it", width: 20, want: []string{"pass", "--insecure-skip-tls-verify", "to skip it"}},
		{name: "a long word overflows on its own line", text: "see /var/log/unifi-cli/unifi.log now", width: 12, want: []string{"see", "/var/log/unifi-cli/unifi.log", "now"}},
		{name: "a code span stays on one line", text: "Check the URL with `unifi ctx get`.", width: 24, want: []string{"Check the URL with", "`unifi ctx get`."}},
		{name: "a code span at the start", text: "`unifi ctx get` lists them all", width: 16, want: []string{"`unifi ctx get`", "lists them all"}},
		{name: "two code spans", text: "Run `a b` or `c d` now", width: 9, want: []string{"Run `a b`", "or `c d`", "now"}},
		{name: "a code span longer than a line breaks at its spaces only", text: "Run `unifi login --local --address https://unifi.local`.", width: 20, want: []string{"Run `unifi login", "--local --address", "https://unifi.local`."}},
		{name: "an unclosed backtick is an ordinary word", text: "the ` mark is odd here", width: 10, want: []string{"the ` mark", "is odd", "here"}},
		{name: "wide characters without spaces may break anywhere", text: "東京オフィスのスイッチ", width: 8, want: []string{"東京オフ", "ィスのス", "イッチ"}},
		{name: "paragraphs are kept", text: "one two\nthree", width: 5, want: []string{"one", "two", "three"}},
		{name: "a line that fits keeps its spacing", text: "unifi ctx get    list contexts", width: 40, want: []string{"unifi ctx get    list contexts"}},
		{name: "only the paragraph that is too long is rewrapped", text: "a   b\none   two   three", width: 9, want: []string{"a   b", "one two", "three"}},
		{name: "an empty text is one empty line", text: "", width: 5, want: []string{""}},
		{name: "unlimited", text: "one\ntwo", width: 0, want: []string{"one", "two"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := format.WrapWords(tc.text, tc.width); !slices.Equal(got, tc.want) {
				t.Errorf("WrapWords(%q, %d) = %q, want %q", tc.text, tc.width, got, tc.want)
			}
		})
	}
}

func TestOrPlaceholder(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		value string
		want  string
	}{
		{name: "empty", value: "", want: "-"},
		{name: "value", value: "NAS", want: "NAS"},
		{name: "blank is a value", value: " ", want: " "},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := format.OrPlaceholder(tc.value); got != tc.want {
				t.Errorf("OrPlaceholder(%q) = %q, want %q", tc.value, got, tc.want)
			}
		})
	}
}

func TestPlural(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		count int
		want  string
	}{
		{name: "none", count: 0, want: "0 policies"},
		{name: "one", count: 1, want: "1 policy"},
		{name: "two", count: 2, want: "2 policies"},
		{name: "many", count: 1200, want: "1200 policies"},
		{name: "minus one", count: -1, want: "-1 policy"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := format.Plural(tc.count, "policy", "policies"); got != tc.want {
				t.Errorf("Plural(%d) = %q, want %q", tc.count, got, tc.want)
			}
		})
	}
}

func TestSentence(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		text string
		want string
	}{
		{name: "empty", text: "", want: ""},
		{name: "lower case", text: `port 5 "NAS" is down`, want: `Port 5 "NAS" is down`},
		{name: "already a sentence", text: "Port 5", want: "Port 5"},
		{name: "the rest is kept", text: "iPad Air connected", want: "IPad Air connected"},
		{name: "non-ASCII letter", text: "über-switch", want: "Über-switch"},
		{name: "digit", text: "5 ports", want: "5 ports"},
		{name: "invalid UTF-8", text: "\xffabc", want: "\xffabc"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := format.Sentence(tc.text); got != tc.want {
				t.Errorf("Sentence(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}

func TestTimestamp(t *testing.T) {
	t.Parallel()

	moment := time.Date(2026, time.March, 14, 19, 55, 7, 0, time.UTC)

	cases := []struct {
		name     string
		moment   time.Time
		location *time.Location
		want     string
	}{
		{name: "its own location", moment: moment, want: "2026-03-14 19:55:07"},
		{name: "another location", moment: moment, location: time.FixedZone("CET", 3600), want: "2026-03-14 20:55:07"},
		{name: "zero time", moment: time.Time{}, location: time.UTC, want: "-"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := format.Timestamp(tc.moment, tc.location); got != tc.want {
				t.Errorf("Timestamp() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestList(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		names []string
		want  string
	}{
		{name: "none", names: nil, want: ""},
		{name: "one", names: []string{"AP Office"}, want: "AP Office"},
		{name: "two", names: []string{"AP Office", "Core Switch"}, want: "AP Office and Core Switch"},
		{name: "three", names: []string{"A", "B", "C"}, want: "A, B and C"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := format.List(tc.names); got != tc.want {
				t.Errorf("List(%q) = %q, want %q", tc.names, got, tc.want)
			}
		})
	}
}

func TestPlain(t *testing.T) {
	t.Parallel()

	painted := "\x1b[48;2;11;12;14m  name   \x1b[0m\n\x1b[1mvalue\x1b[0m  \n\n   "
	if got := format.Plain(painted); got != "  name\nvalue\n\n" {
		t.Errorf("Plain = %q", got)
	}
}
