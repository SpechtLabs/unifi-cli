package shell_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	unifimocks "github.com/spechtlabs/unifi-cli/pkg/client/unifi/mocks"
	engine "github.com/spechtlabs/unifi-cli/pkg/shell"
	"github.com/spechtlabs/unifi-cli/pkg/shell/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	view "github.com/spechtlabs/unifi-cli/pkg/tui/views/shell"
)

// goldenWidth is the width the goldens are rendered at.
const goldenWidth = 100

// newEngine returns a shell on the mock backend that renders with the
// golden theme at a fixed width and clock.
func newEngine(t *testing.T, width int) *engine.Shell {
	t.Helper()

	return engine.New(mocks.NewBackend(),
		engine.WithRenderer(view.NewRenderer(tuitest.Theme())),
		engine.WithClock(func() time.Time { return unifimocks.ReferenceTime().Add(90 * time.Minute) }),
		engine.WithVersion("0.4.0"),
		engine.WithWidth(width),
	)
}

// transcript runs lines and returns the output and the problem of the last
// one, the way the interactive shell prints them.
func transcript(t *testing.T, shell *engine.Shell, lines ...string) string {
	t.Helper()

	var last engine.Result

	for index, line := range lines {
		last = shell.Execute(t.Context(), line)
		if last.Err != nil && index < len(lines)-1 {
			t.Fatalf("setup line %q failed: %v", line, last.Err)
		}
	}

	parts := []string{}
	if last.Output != "" {
		parts = append(parts, last.Output)
	}

	if last.Problem != "" {
		parts = append(parts, last.Problem)
	}

	return strings.Join(parts, "\n")
}

func TestRenderCommands(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
	}{
		{name: "show-devices", lines: []string{"show devices"}},
		{name: "show-device", lines: []string{"show device Core"}},
		{name: "show-device-ap", lines: []string{"show device AP Living Room"}},
		{name: "show-interfaces", lines: []string{"show interfaces"}},
		{name: "show-interfaces-status", lines: []string{"show interfaces status"}},
		{name: "show-interface", lines: []string{"show interfaces Core 2"}},
		{name: "show-clients", lines: []string{"show clients"}},
		{name: "show-clients-include", lines: []string{"show clients | include GHz"}},
		{name: "show-clients-empty", lines: []string{`show clients name == "zzz"`}},
		{name: "show-poe", lines: []string{"show poe"}},
		{name: "show-vlans", lines: []string{"show vlans"}},
		{name: "show-wifi", lines: []string{"show wifi"}},
		{name: "show-events", lines: []string{"show events 5"}},
		{name: "show-topology", lines: []string{"show topology"}},
		{name: "show-sites", lines: []string{"show sites"}},
		{name: "show-version", lines: []string{"show version"}},
		{name: "show-running-config", lines: []string{"show running-config network"}},
		{name: "help", lines: []string{"help"}},
		{name: "configure", lines: []string{"conf t"}},
		{name: "interface-confirmation", lines: []string{"conf t", "int Core NAS", "poe auto"}},
		{name: "interface-enter", lines: []string{"conf t", "int Core NAS"}},
		{name: "interface-show", lines: []string{"conf t", "int Core NAS", "shutdown", "y", "show"}},
		{name: "resource-enter", lines: []string{"conf t", "network IoT"}},
		{name: "resource-discarded", lines: []string{"conf t", "network IoT", "vlan 30", "exit"}},
		{name: "resource-new-discarded", lines: []string{"conf t", "network Typo", "end"}},
		{name: "resource-secret", lines: []string{"conf t", "wifi Nordlicht", "set securityConfiguration.passphrase hunter2-hunter2", "show"}},
		{name: "range-show", lines: []string{"conf t", "int range Core 1-4", "show"}},
		{name: "resource-staged", lines: []string{"conf t", "network IoT", "vlan 30"}},
		{name: "resource-diff", lines: []string{"conf t", "network IoT", "vlan 30", "set description \"IoT things\"", "unset isolationEnabled", "diff"}},
		{name: "resource-show", lines: []string{"conf t", "network IoT", "vlan 30", "show"}},
		{name: "resource-commit", lines: []string{"conf t", "network IoT", "vlan 30", "disable", "commit"}},
		{name: "resource-new", lines: []string{"conf t", "network Lab"}},
		{name: "resource-diff-empty", lines: []string{"conf t", "network IoT", "diff"}},
		{name: "action-success", lines: []string{"locate Core"}},
		{name: "action-canceled", lines: []string{"reload Core", "n"}},
		{name: "error-invalid", lines: []string{"show devises"}},
		{name: "error-ambiguous", lines: []string{"conf t", "d"}},
		{name: "error-incomplete", lines: []string{"show firewall"}},
		{name: "error-in-sub-mode", lines: []string{"conf t", "int Core NAS", "poe sideways"}},
		{name: "error-not-found", lines: []string{"reload Nowhere"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			shell := newEngine(t, goldenWidth)

			rendered := transcript(t, shell, tc.lines...)
			componenttest.AssertFits(t, rendered, goldenWidth)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderHelp(t *testing.T) {
	cases := []struct {
		name  string
		setup []string
		text  string
	}{
		{name: "question-exec", text: ""},
		{name: "question-show", text: "show "},
		{name: "question-partial", text: "show i"},
		{name: "question-device", text: "reload "},
		{name: "question-complete", text: "show version "},
		{name: "question-pipe", text: "show clients | "},
		{name: "question-invalid", text: "show bogus "},
		{name: "question-config", setup: []string{"conf t"}, text: ""},
		{name: "question-interface", setup: []string{"conf t", "int Core NAS"}, text: ""},
		{name: "question-network", setup: []string{"conf t", "network IoT"}, text: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			shell := newEngine(t, goldenWidth)

			if refreshErr := shell.Refresh(t.Context()); refreshErr != nil {
				t.Fatalf("refresh: %v", refreshErr)
			}

			transcript(t, shell, tc.setup...)

			rendered := view.NewRenderer(tuitest.Theme()).Render(shell.Help(tc.text), goldenWidth)
			componenttest.AssertFits(t, rendered, goldenWidth)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderNeverOverflows(t *testing.T) {
	lines := [][]string{
		{"show devices"}, {"show interfaces"}, {"show clients"}, {"show device Core"}, {"show topology"},
		{"show events"}, {"show running-config"}, {"help"}, {"show devises"}, {"reload Nowhere"},
		{"conf t", "network IoT", "set description \"a very long description of this network that goes on\"", "diff"},
	}

	for _, width := range componenttest.Widths() {
		for _, sequence := range lines {
			shell := newEngine(t, width)
			componenttest.AssertFits(t, transcript(t, shell, sequence...), width)
		}
	}
}

func TestRenderASCII(t *testing.T) {
	backend := mocks.NewBackend()
	shell := engine.New(backend,
		engine.WithRenderer(view.NewRenderer(tuitest.ASCIITheme())),
		engine.WithClock(unifimocks.ReferenceTime),
		engine.WithWidth(goldenWidth),
	)

	tuitest.Golden(t, "ascii-show-interfaces", transcript(t, shell, "show interfaces"))
	tuitest.Golden(t, "ascii-resource-commit", transcript(t, shell, "conf t", "network IoT", "vlan 30", "commit"))
	tuitest.Golden(t, "ascii-error", transcript(t, shell, "bogus"))
}

func TestPrompt(t *testing.T) {
	cases := []struct {
		name   string
		prompt engine.Prompt
	}{
		{name: "prompt-exec", prompt: engine.Prompt{Context: "home", Site: "Default"}},
		{name: "prompt-config", prompt: engine.Prompt{Context: "home", Site: "Default", Mode: "config", Privileged: true}},
		{name: "prompt-interface", prompt: engine.Prompt{Context: "home", Site: "Lake House", Mode: "config-if:Core Switch/NAS", Privileged: true}},
		{name: "prompt-confirm", prompt: engine.Prompt{Confirm: `Proceed with reload of "Core Switch"?`}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rendered := view.Prompt(tuitest.Theme(), tc.prompt)

			// The styled prompt must have the text of the plain one, or the
			// cursor and the error caret would be misplaced.
			if stripped := ansi.Strip(rendered); stripped != tc.prompt.String() {
				t.Errorf("styled prompt reads %q, plain prompt %q", stripped, tc.prompt.String())
			}

			tuitest.Golden(t, tc.name, rendered+"|")
		})
	}
}

func TestBanner(t *testing.T) {
	welcome := view.Welcome{Version: "0.4.0", Controller: "udm", Network: "10.0.160", Site: "Default"}

	tuitest.Golden(t, "banner", view.Banner(tuitest.Theme(), welcome, goldenWidth))
	tuitest.Golden(t, "banner-narrow", view.Banner(tuitest.Theme(), welcome, 40))
	tuitest.Golden(t, "banner-ascii", view.Banner(tuitest.ASCIITheme(), view.Welcome{Version: "0.4.0", Controller: "udm", Site: "Default"}, goldenWidth))

	for _, width := range componenttest.Widths() {
		componenttest.AssertFits(t, view.Banner(tuitest.Theme(), welcome, width), width)
	}
}

func TestMenu(t *testing.T) {
	names := []string{"auto", "off", "passthrough", "24v", "cycle"}
	candidates := make([]engine.Candidate, 0, len(names))

	for _, name := range names {
		candidates = append(candidates, engine.Candidate{Text: name, Description: "PoE setting " + name})
	}

	const manyCount = 12

	many := make([]engine.Candidate, 0, manyCount)
	for index := range manyCount {
		many = append(many, engine.Candidate{Text: "Port " + strconv.Itoa(index+1), Description: "Port name or number"})
	}

	if rendered := view.Menu(tuitest.Theme(), nil, -1, goldenWidth); rendered != "" {
		t.Errorf("an empty menu renders %q", rendered)
	}

	tuitest.Golden(t, "menu", view.Menu(tuitest.Theme(), candidates, -1, goldenWidth))
	tuitest.Golden(t, "menu-selected", view.Menu(tuitest.Theme(), candidates, 2, goldenWidth))
	tuitest.Golden(t, "menu-long", view.Menu(tuitest.Theme(), many, 0, goldenWidth))
	tuitest.Golden(t, "menu-scrolled", view.Menu(tuitest.Theme(), many, 10, goldenWidth))

	for _, width := range componenttest.Widths() {
		componenttest.AssertFits(t, view.Menu(tuitest.Theme(), many, 3, width), width)
	}
}

// TestASCIIThemeDrawsOnlyASCII guards the ASCII glyph set: the goldens
// rendered with it must not hold a single non-ASCII rune.
func TestASCIIThemeDrawsOnlyASCII(t *testing.T) {
	t.Parallel()

	componenttest.AssertASCIIGoldens(t)
}
