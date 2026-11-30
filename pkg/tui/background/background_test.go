package background_test

import (
	"strings"
	"testing"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/tui/background"
)

// fakeTerminal answers a query from a script, each byte after a delay.
type fakeTerminal struct {
	// pending is input that was typed before the query.
	pending bool

	// answer is what the terminal sends once it was asked.
	answer string

	// delay is how long every byte takes to arrive.
	delay time.Duration

	// silent makes the terminal answer nothing: Next waits out the deadline.
	silent bool

	written strings.Builder
	unread  []byte
	closed  bool
	offset  int
}

func (terminal *fakeTerminal) Write(data []byte) (int, error) {
	return terminal.written.Write(data)
}

func (terminal *fakeTerminal) Pending() bool {
	return terminal.pending
}

func (terminal *fakeTerminal) Next(deadline time.Time) (byte, bool) {
	if terminal.silent || terminal.offset >= len(terminal.answer) {
		time.Sleep(time.Until(deadline))

		return 0, false
	}

	if terminal.delay > 0 {
		if time.Until(deadline) < terminal.delay {
			time.Sleep(time.Until(deadline))

			return 0, false
		}

		time.Sleep(terminal.delay)
	}

	value := terminal.answer[terminal.offset]
	terminal.offset++

	return value, true
}

func (terminal *fakeTerminal) Unread(input []byte) {
	terminal.unread = append(terminal.unread, input...)
}

func (terminal *fakeTerminal) Close() error {
	terminal.closed = true

	return nil
}

// The replies of terminals.
const (
	attributes = "\x1b[?62;22c"
	darkBEL    = "\x1b]11;rgb:1e1e/1e1e/2e2e\x07"
	darkST     = "\x1b]11;rgb:0000/0000/0000\x1b\\"
	lightST    = "\x1b]11;rgb:ffff/ffff/ffff\x1b\\"
	lightShort = "\x1b]11;rgb:ff/fa/f0\x07"
	lightAlpha = "\x1b]11;rgba:f0f0/f0f0/f0f0/ffff\x1b\\"
)

func TestQuery(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		terminal     *fakeTerminal
		wantDark     bool
		wantAnswered bool
		wantUnread   string
		wantUnasked  bool
		wantLeft     int
	}{
		{name: "a dark background, ended by BEL", terminal: &fakeTerminal{answer: darkBEL + attributes}, wantDark: true, wantAnswered: true},
		{name: "a dark background, ended by ST", terminal: &fakeTerminal{answer: darkST + attributes}, wantDark: true, wantAnswered: true},
		{name: "a light background", terminal: &fakeTerminal{answer: lightST + attributes}, wantAnswered: true},
		{name: "two hex digits per channel", terminal: &fakeTerminal{answer: lightShort + attributes}, wantAnswered: true},
		{name: "a color with an alpha channel", terminal: &fakeTerminal{answer: lightAlpha + attributes}, wantAnswered: true},
		{name: "a terminal that only knows the device attributes", terminal: &fakeTerminal{answer: attributes}},
		{name: "a color the terminal names instead of spelling out", terminal: &fakeTerminal{answer: "\x1b]11;black\x07" + attributes}},
		{name: "a malformed color", terminal: &fakeTerminal{answer: "\x1b]11;rgb:zz/00/00\x07" + attributes}},
		{
			name:     "what the user typed during the query is handed back",
			terminal: &fakeTerminal{answer: "ls" + darkBEL + " -l" + attributes + "\r"},
			wantDark: true, wantAnswered: true, wantUnread: "ls -l", wantLeft: 1,
		},
		{
			name:     "typing without any reply is handed back",
			terminal: &fakeTerminal{answer: "git status"},
			// The terminal says nothing more: the budget runs out.
			wantUnread: "git status",
		},
		{
			name:     "an unfinished reply is dropped, not handed back as typing",
			terminal: &fakeTerminal{answer: "x\x1b]11;rgb:00"},
			// The reply never ends: the budget runs out.
			wantUnread: "x",
		},
		{name: "input typed before the query skips the query", terminal: &fakeTerminal{pending: true, answer: darkBEL + attributes}, wantUnasked: true, wantLeft: len(darkBEL + attributes)},
		{name: "nothing is read past the end of the replies", terminal: &fakeTerminal{answer: darkBEL + attributes + "typed later"}, wantDark: true, wantAnswered: true, wantLeft: len("typed later")},
		{name: "endless garbage stops the query", terminal: &fakeTerminal{answer: strings.Repeat("x", 4096)}, wantUnread: strings.Repeat("x", 256), wantLeft: 4096 - 256},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dark, answered := background.Query(tc.terminal, 30*time.Millisecond, time.Now)
			if answered != tc.wantAnswered || (answered && dark != tc.wantDark) {
				t.Errorf("Query = dark %t, answered %t; want %t, %t", dark, answered, tc.wantDark, tc.wantAnswered)
			}

			if asked := tc.terminal.written.Len() > 0; asked == tc.wantUnasked {
				t.Errorf("the terminal was asked = %t, want %t", asked, !tc.wantUnasked)
			}

			if !tc.wantUnasked && !strings.Contains(tc.terminal.written.String(), "\x1b]11;?") {
				t.Errorf("the request %q does not ask for the background", tc.terminal.written.String())
			}

			if string(tc.terminal.unread) != tc.wantUnread {
				t.Errorf("handed back %q, want %q", tc.terminal.unread, tc.wantUnread)
			}

			if left := len(tc.terminal.answer) - tc.terminal.offset; left != tc.wantLeft {
				t.Errorf("%d bytes of input were left unread, want %d", left, tc.wantLeft)
			}
		})
	}
}

// TestQueryNeverExceedsItsBudget is the guard against the regression this
// package exists for: a terminal that does not answer must cost the budget
// and not a moment more that a person would notice.
func TestQueryNeverExceedsItsBudget(t *testing.T) {
	t.Parallel()

	const (
		budget = 100 * time.Millisecond
		limit  = 250 * time.Millisecond
	)

	cases := []struct {
		name     string
		terminal *fakeTerminal
	}{
		{name: "a terminal that answers nothing", terminal: &fakeTerminal{silent: true}},
		{name: "a terminal that answers too slowly", terminal: &fakeTerminal{answer: darkBEL + attributes, delay: 20 * time.Millisecond}},
		{name: "a terminal that trickles garbage forever", terminal: &fakeTerminal{answer: strings.Repeat("x", 1<<20), delay: 9 * time.Millisecond}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			started := time.Now()
			_, answered := background.Query(tc.terminal, budget, time.Now)
			elapsed := time.Since(started)

			if answered {
				t.Errorf("a terminal that did not answer in time counted as answered")
			}

			if elapsed > limit {
				t.Errorf("the query took %s, want at most %s for a budget of %s", elapsed, limit, budget)
			}
		})
	}

	t.Run("a terminal that answers costs next to nothing", func(t *testing.T) {
		t.Parallel()

		started := time.Now()
		_, answered := background.Query(&fakeTerminal{answer: darkBEL + attributes}, budget, time.Now)

		if elapsed := time.Since(started); !answered || elapsed > budget/2 {
			t.Errorf("answered %t after %s, want an answer well within the budget", answered, elapsed)
		}
	})

	t.Run("a terminal without the color query costs next to nothing", func(t *testing.T) {
		t.Parallel()

		started := time.Now()
		_, answered := background.Query(&fakeTerminal{answer: attributes}, budget, time.Now)

		if elapsed := time.Since(started); answered || elapsed > budget/2 {
			t.Errorf("answered %t after %s, want no answer well within the budget", answered, elapsed)
		}
	})
}

func environment(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, set := values[key]

		return value, set
	}
}

func TestFromEnvironment(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		value     string
		unset     bool
		wantDark  bool
		wantKnown bool
	}{
		{name: "light on dark", value: "15;0", wantDark: true, wantKnown: true},
		{name: "dark on light", value: "0;15", wantKnown: true},
		{name: "white background", value: "0;7", wantKnown: true},
		{name: "bright black background", value: "15;8", wantDark: true, wantKnown: true},
		{name: "rxvt's three fields", value: "0;default;15", wantKnown: true},
		{name: "blue background", value: "7;4", wantDark: true, wantKnown: true},
		{name: "a default background says nothing", value: "15;default"},
		{name: "one field says nothing", value: "15"},
		{name: "out of range says nothing", value: "0;42"},
		{name: "empty says nothing", value: ""},
		{name: "unset says nothing", unset: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			values := map[string]string{"COLORFGBG": tc.value}
			if tc.unset {
				values = nil
			}

			dark, known := background.FromEnvironment(environment(values))
			if known != tc.wantKnown || (known && dark != tc.wantDark) {
				t.Errorf("FromEnvironment = dark %t, known %t; want %t, %t", dark, known, tc.wantDark, tc.wantKnown)
			}
		})
	}
}

func TestMultiplexedAndIdentity(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		values map[string]string
		want   bool
	}{
		{name: "a plain terminal", values: map[string]string{"TERM": "xterm-256color"}},
		{name: "tmux by its variable", values: map[string]string{"TERM": "xterm-256color", "TMUX": "/tmp/tmux-501/default,1,0"}, want: true},
		{name: "screen by its variable", values: map[string]string{"STY": "1234.pts-0.host"}, want: true},
		{name: "tmux by the terminal type", values: map[string]string{"TERM": "tmux-256color"}, want: true},
		{name: "screen by the terminal type", values: map[string]string{"TERM": "screen.xterm-256color"}, want: true},
		{name: "an empty variable does not count", values: map[string]string{"TMUX": ""}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := background.Multiplexed(environment(tc.values)); got != tc.want {
				t.Errorf("Multiplexed = %t, want %t", got, tc.want)
			}
		})
	}

	base := map[string]string{"TERM_PROGRAM": "iTerm.app", "TERM": "xterm-256color", "ITERM_PROFILE": "Dark", "HOME": "/home/a"}
	same := map[string]string{"TERM_PROGRAM": "iTerm.app", "TERM": "xterm-256color", "ITERM_PROFILE": "Dark", "HOME": "/home/b", "PWD": "/tmp"}
	otherProfile := map[string]string{"TERM_PROGRAM": "iTerm.app", "TERM": "xterm-256color", "ITERM_PROFILE": "Light"}
	inTmux := map[string]string{"TERM_PROGRAM": "iTerm.app", "TERM": "xterm-256color", "ITERM_PROFILE": "Dark", "TMUX": "/tmp/tmux,1,0"}
	otherTmux := map[string]string{"TERM_PROGRAM": "iTerm.app", "TERM": "xterm-256color", "ITERM_PROFILE": "Dark", "TMUX": "/tmp/tmux,9,9"}

	identity := background.Identity(environment(base))

	if background.Identity(environment(same)) != identity {
		t.Errorf("variables that do not describe the terminal changed its identity")
	}

	if background.Identity(environment(otherProfile)) == identity {
		t.Errorf("another profile has the same identity")
	}

	if background.Identity(environment(inTmux)) == identity {
		t.Errorf("the same terminal inside tmux has the same identity")
	}

	if background.Identity(environment(inTmux)) != background.Identity(environment(otherTmux)) {
		t.Errorf("which tmux session it is changed the identity")
	}
}
