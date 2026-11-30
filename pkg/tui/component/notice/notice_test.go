package notice_test

import (
	"strings"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
)

// unreachable returns the notice of a controller that cannot be reached.
func unreachable(noticeTheme theme.Theme) notice.Notice {
	return notice.Error(noticeTheme, "The controller at https://192.168.1.1 could not be reached.",
		[]string{
			"Check the controller URL with `unifi context get`.",
			"Make sure this machine is on the same network as the controller, or connected to it through a VPN.",
		},
		[]string{
			"The request to list the sites failed.",
			`Get "https://192.168.1.1/proxy/network/integration/v1/sites": dial tcp 192.168.1.1:443: i/o timeout`,
		})
}

func TestRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		width  int
		notice notice.Notice
	}{
		{name: "success", width: 0, notice: notice.Success(tuitest.Theme(), `Adopted "USW Pro 24 PoE".`)},
		{name: "success-hints", width: 0, notice: notice.Success(tuitest.Theme(), `Adopted "USW Pro 24 PoE".`,
			"Follow its progress with `unifi device get`.", "Rename it with `unifi device set`.")},
		{name: "info", width: 0, notice: notice.Info(tuitest.Theme(), "No clients match the filter.")},
		{name: "warning", width: 0, notice: notice.Warning(tuitest.Theme(), "The controller runs an older Network version than this CLI was tested with.", "Update the controller to 9.0 or newer.")},
		{name: "details", width: 0, notice: notice.New(tuitest.Theme(), notice.WithKind(notice.KindSuccess), notice.WithMessage("Applied 3 changes."),
			notice.WithDetails("2 networks updated", "1 firewall rule created"), notice.WithHints("Review them with `unifi network get`."))},
		{name: "error", width: 0, notice: unreachable(tuitest.Theme())},
		{name: "error-wrapped", width: 48, notice: unreachable(tuitest.Theme())},
		{name: "error-plain", width: 0, notice: notice.Error(tuitest.Theme(), "The site \"lab\" does not exist.", nil, nil)},
		{name: "error-hints", width: 60, notice: notice.New(tuitest.Theme(), notice.WithKind(notice.KindError), notice.WithMessage("The device is offline."),
			notice.WithAdvice("Check its uplink."), notice.WithHints("See `unifi device describe`."))},
		{name: "wrapped", width: 30, notice: notice.Success(tuitest.Theme(), "東京オフィスのスイッチを正常に登録しました。", "Follow its progress with `unifi device get`.")},
		{name: "ascii", width: 60, notice: unreachable(tuitest.ASCIITheme())},
		{name: "ascii-success", width: 60, notice: notice.Success(tuitest.ASCIITheme(), "Saved.", "Run `unifi context get`.")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := tc.notice.Render(tc.width)

			assertOnlyWordsOverflow(t, rendered, tc.width)
			tuitest.Golden(t, tc.name, rendered)
		})
	}
}

func TestRenderOnlyOverflowsWithUnbreakableWords(t *testing.T) {
	t.Parallel()

	for _, width := range componenttest.Widths() {
		assertOnlyWordsOverflow(t, unreachable(tuitest.Theme()).Render(width), width)
		assertOnlyWordsOverflow(t, notice.Success(tuitest.Theme(), "Saved the context.", "Run `unifi context get`.").Render(width), width)
	}
}

func TestRenderKeepsCopyableTextWhole(t *testing.T) {
	t.Parallel()

	rendered := tuitest.Strip(notice.Error(tuitest.Theme(), "The TLS certificate of the controller is not trusted.",
		[]string{
			"Pass `--insecure-skip-tls-verify` to skip the verification for this controller.",
			"Details are in the log: /Users/someone/.local/state/unifi-cli/unifi.log",
			"Sign in again with `unifi login --local --address https://192.168.1.1`.",
		}, nil).Render(44))

	for _, whole := range []string{"`--insecure-skip-tls-verify`", "/Users/someone/.local/state/unifi-cli/unifi.log", "--address", "https://192.168.1.1`."} {
		if !strings.Contains(rendered, whole) {
			t.Errorf("%q was broken across lines:\n%s", whole, rendered)
		}
	}
}

// assertOnlyWordsOverflow fails when a line is wider than width for any
// reason other than holding a single word that cannot be broken: a notice
// overflows rather than break a path or a flag.
func assertOnlyWordsOverflow(t *testing.T, rendered string, width int) {
	t.Helper()

	if width <= 0 {
		return
	}

	for index, line := range strings.Split(tuitest.Strip(rendered), "\n") {
		words := strings.Fields(line)
		if format.Width(line) <= width || len(words) == 0 {
			continue
		}

		// A marker ("✗", "•", "→") may precede the word on its line.
		if len(words) > 2 || len(words) == 2 && format.Width(words[0]) > 1 {
			t.Errorf("line %d is %d cells wide, want at most %d: %q", index+1, format.Width(line), width, line)
		}
	}
}

// TestASCIIThemeDrawsOnlyASCII guards the ASCII glyph set: the goldens
// rendered with it must not hold a single non-ASCII rune.
func TestASCIIThemeDrawsOnlyASCII(t *testing.T) {
	t.Parallel()

	componenttest.AssertASCIIGoldens(t)
}
