package shell

import (
	"strconv"
	"strings"

	"github.com/spechtlabs/unifi-cli/pkg/shell"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/logo"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// maxMenuRows is the number of completion candidates shown at once.
const maxMenuRows = 8

// Prompt renders the prompt of the shell: context and site dimmed, the mode
// in the primary color, and "#" in configuration modes where exec mode has
// ">". Its text is exactly prompt.String(), so widths agree.
func Prompt(shellTheme theme.Theme, prompt shell.Prompt) string {
	if prompt.Confirm != "" {
		return shellTheme.Style(theme.ToneWarning).Bold(true).Render(prompt.Confirm) +
			shellTheme.Style(theme.ToneMuted).Render(" [confirm]") + " "
	}

	rendered := shellTheme.Style(theme.ToneMuted).Render(prompt.Context + "/" + prompt.Site)

	if prompt.Mode != "" {
		rendered += shellTheme.Style(theme.TonePrimary).Render("(" + prompt.Mode + ")")
	}

	if prompt.Privileged {
		return rendered + shellTheme.Style(theme.TonePrimary).Bold(true).Render("#") + " "
	}

	return rendered + shellTheme.Style(theme.ToneText).Bold(true).Render(">") + " "
}

// Welcome describes what the welcome banner says.
type Welcome struct {
	// Version is the version of unifi-cli.
	Version string

	// Controller is the name of the controller the shell is attached to.
	Controller string

	// Network is the UniFi Network version of the controller, empty when
	// unknown.
	Network string

	// Site is the name of the site commands act on.
	Site string
}

// Banner renders the welcome banner: the logo, where the shell is connected
// to, and how to get help.
func Banner(shellTheme theme.Theme, welcome Welcome, width int) string {
	banner := logo.New(shellTheme,
		logo.WithTagline("Interactive shell for UniFi Network"),
		logo.WithVersion(welcome.Version),
	).Render(width)

	connection := "Connected to " + welcome.Controller
	if welcome.Network != "" {
		connection += " (UniFi Network " + welcome.Network + ")"
	}

	connection += ", site " + welcome.Site + "."

	muted := shellTheme.Style(theme.ToneMuted)
	key := shellTheme.Style(theme.TonePrimary)

	hint := muted.Render("Type ") + key.Render("?") + muted.Render(" for what can follow, ") +
		key.Render("tab") + muted.Render(" to complete, ") +
		key.Render("help") + muted.Render(" for the manual, ") +
		key.Render("exit") + muted.Render(" to leave.")

	if width > 0 && format.Width(hint) > width {
		hint = muted.Render("Type ") + key.Render("?") + muted.Render(" for help.")
	}

	lines := []string{banner, ""}

	for _, line := range format.Wrap(connection, width) {
		lines = append(lines, shellTheme.Style(theme.ToneText).Render(line))
	}

	return format.Clamp(strings.Join(append(lines, hint), "\n"), width, shellTheme.Glyphs.Ellipsis)
}

// Menu renders the completion candidates below the prompt: one per line
// with its description, the selected one highlighted, scrolled so that the
// selection stays visible. A selection of -1 highlights nothing.
func Menu(shellTheme theme.Theme, candidates []shell.Candidate, selected, width int) string {
	if len(candidates) == 0 {
		return ""
	}

	first := 0
	if selected >= maxMenuRows {
		first = selected - maxMenuRows + 1
	}

	last := min(len(candidates), first+maxMenuRows)

	textWidth := 0
	for _, candidate := range candidates[first:last] {
		textWidth = max(textWidth, format.Width(candidate.Text))
	}

	muted := shellTheme.Style(theme.ToneMuted)
	lines := make([]string, 0, maxMenuRows+1)

	for index := first; index < last; index++ {
		candidate := candidates[index]
		text := format.PadRight(candidate.Text, textWidth)

		line := helpIndent + shellTheme.Style(theme.ToneText).Render(text)
		if index == selected {
			line = shellTheme.Style(theme.TonePrimary).Bold(true).Render(shellTheme.Glyphs.ArrowRight + " " + text)
		}

		if candidate.Description != "" {
			line += strings.Repeat(" ", helpGap) + muted.Render(candidate.Description)
		}

		lines = append(lines, line)
	}

	if hidden := len(candidates) - (last - first); hidden > 0 {
		lines = append(lines, helpIndent+muted.Render(strconv.Itoa(hidden)+" more, tab cycles"))
	}

	return format.Clamp(strings.Join(lines, "\n"), width, shellTheme.Glyphs.Ellipsis)
}
