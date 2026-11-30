// Package background finds out whether the terminal has a dark or a light
// background, so that the "auto" color scheme can pick the matching theme
// variant, and it does so without ever making a command wait noticeably.
//
// There are three sources, cheapest first:
//
//   - the environment: some terminals export COLORFGBG;
//   - the terminal itself: it is asked for its background color (OSC 11) on
//     the controlling terminal, with a budget of a tenth of a second;
//   - nothing: the caller falls back to dark.
//
// The answer of the terminal is worth caching by Identity, which names the
// terminal session from the environment; this package does not cache.
//
//	background.go  the environment, the terminal's identity, the query
//	reply.go       parsing what a terminal answers
//	tty_unix.go    the controlling terminal on Unix
//	tty_other.go   platforms without one
package background

import (
	"io"
	"strconv"
	"strings"
	"time"
)

// DefaultBudget is how long a query may take in total. A terminal that
// answers does so within a few milliseconds; one that does not answer costs
// exactly this once, after which the caller's cache remembers that.
const DefaultBudget = 100 * time.Millisecond

// request asks for the background color (OSC 11) and then for the device
// attributes (DA1). Every terminal answers DA1, and answers in order, so the
// DA1 reply marks the end: a terminal that does not know OSC 11 is
// recognized as soon as it answers, without waiting for the budget.
const request = "\x1b]11;?\x1b\\\x1b[c"

// Terminal is the controlling terminal as the query needs it. Open returns
// the real one; tests supply a fake.
type Terminal interface {
	io.Writer

	// Pending reports whether input is waiting that was typed before the
	// query: the query is then skipped, because reading the reply would
	// have to read that input first.
	Pending() bool

	// Next returns the next byte of input. It waits until the deadline
	// at most and reports false when nothing arrived.
	Next(deadline time.Time) (value byte, ok bool)

	// Unread hands input that turned out not to be part of a reply back to
	// the terminal's input queue, as far as the platform allows.
	Unread(input []byte)

	// Close puts the terminal back into the mode it was opened in.
	Close() error
}

// Query asks a terminal for its background color. It reports whether the
// background is dark and whether the terminal answered at all; without an
// answer the first result is meaningless. It never takes longer than the
// budget, reads nothing beyond the terminal's reply, and hands back what the
// user typed in the meantime.
func Query(terminal Terminal, budget time.Duration, now func() time.Time) (dark, answered bool) {
	if terminal.Pending() {
		return false, false
	}

	deadline := now().Add(budget)

	if _, writeErr := io.WriteString(terminal, request); writeErr != nil {
		return false, false
	}

	received := reply{}

	for !received.complete() {
		value, ok := terminal.Next(deadline)
		if !ok {
			break
		}

		received.add(value)
	}

	if typed := received.typed(); len(typed) > 0 {
		terminal.Unread(typed)
	}

	return received.dark()
}

// Detect asks the controlling terminal for its background color within the
// budget. It reports no answer when there is no controlling terminal.
func Detect(budget time.Duration) (dark, answered bool) {
	terminal, openErr := Open()
	if openErr != nil {
		return false, false
	}

	defer func() { _ = terminal.Close() }()

	return Query(terminal, budget, time.Now)
}

// FromEnvironment reads the background from COLORFGBG, which rxvt, Konsole
// and some others export as "<foreground>;<background>" in ANSI color
// numbers. It reports whether the variable said anything.
func FromEnvironment(lookupEnv func(string) (string, bool)) (dark, known bool) {
	value, set := lookupEnv("COLORFGBG")
	if !set {
		return false, false
	}

	fields := strings.Split(value, ";")

	color, parseErr := strconv.Atoi(strings.TrimSpace(fields[len(fields)-1]))
	if parseErr != nil || len(fields) < 2 || color < 0 || color > 15 {
		return false, false
	}

	// White (7) and the bright colors except bright black (8) are light.
	return color < 7 || color == 8, true
}

// Multiplexed reports whether the terminal is tmux or screen. They sit
// between the program and the real terminal and do not reliably pass a
// color query through, so the query is skipped inside them.
func Multiplexed(lookupEnv func(string) (string, bool)) bool {
	for _, variable := range []string{"TMUX", "STY"} {
		if value, set := lookupEnv(variable); set && value != "" {
			return true
		}
	}

	name, _ := lookupEnv("TERM")

	return strings.HasPrefix(name, "screen") || strings.HasPrefix(name, "tmux")
}

// identityVariables are the environment variables that tell one terminal
// session from another: the program and its version, the terminal type, and
// the window, tab or profile where the terminal exports one. Two sessions
// with the same values are taken to have the same background.
func identityVariables() []string {
	return []string{
		"TERM_PROGRAM", "TERM_PROGRAM_VERSION", "TERM", "COLORTERM", "COLORFGBG",
		"ITERM_PROFILE", "ITERM_SESSION_ID", "TERM_SESSION_ID", "KITTY_WINDOW_ID", "WEZTERM_PANE",
		"WT_SESSION", "ALACRITTY_WINDOW_ID", "KONSOLE_DBUS_SESSION", "VTE_VERSION", "SSH_TTY",
	}
}

// Identity names the terminal session from the environment, as a key for
// caching what the terminal answered. Whether a multiplexer is in between is
// part of the identity; which one is not.
func Identity(lookupEnv func(string) (string, bool)) string {
	parts := make([]string, 0, len(identityVariables())+1)

	for _, variable := range identityVariables() {
		value, _ := lookupEnv(variable)
		parts = append(parts, variable+"="+value)
	}

	return strings.Join(append(parts, "multiplexed="+strconv.FormatBool(Multiplexed(lookupEnv))), "\n")
}
