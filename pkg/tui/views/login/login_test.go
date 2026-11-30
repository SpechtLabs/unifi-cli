package login_test

import (
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/componenttest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
	"github.com/spechtlabs/unifi-cli/pkg/tui/tuitest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/views/login"
)

// width is the terminal width the goldens are rendered at.
const width = 80

func sampleResult() login.Result {
	return login.Result{
		Mode: login.ModeCloud, Account: "home", CredentialStore: "keyring",
		Contexts: []login.Context{
			{Name: "home", Account: "home", Controller: "home", Target: "Dream Machine Pro Max", Site: "Default", Current: true},
		},
	}
}

func TestGuideAndSuccessGoldens(t *testing.T) {
	t.Parallel()

	several := sampleResult()
	several.Account = "ui"
	several.Contexts = []login.Context{
		{Name: "dream-machine-pro-max", Account: "ui", Controller: "dream-machine-pro-max", Target: "Dream Machine Pro Max", Site: "Default", Current: true},
		{Name: "lake-house-gateway", Account: "ui", Controller: "lake-house-gateway", Target: "Lake House Gateway", Site: ""},
	}

	local := sampleResult()
	local.Mode = login.ModeLocal
	local.Contexts[0].Target = "https://192.168.1.1"
	local.Contexts[0].Current = false

	cases := []struct {
		name   string
		render func(theme.Theme) string
	}{
		{name: "welcome_cloud", render: func(th theme.Theme) string { return login.Welcome(th, login.ModeCloud, width) }},
		{name: "welcome_local", render: func(th theme.Theme) string { return login.Welcome(th, login.ModeLocal, width) }},
		{name: "welcome_sso", render: func(th theme.Theme) string { return login.Welcome(th, login.ModeSSO, width) }},
		{name: "success_sso_session", render: func(th theme.Theme) string {
			signedIn := sampleResult()
			signedIn.Mode, signedIn.SessionStored = login.ModeSSO, true

			return login.Success(th, signedIn, width)
		}},
		{name: "success_one", render: func(th theme.Theme) string { return login.Success(th, sampleResult(), width) }},
		{name: "success_several", render: func(th theme.Theme) string { return login.Success(th, several, width) }},
		{name: "success_local_no_switch", render: func(th theme.Theme) string { return login.Success(th, local, width) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rendered := tc.render(tuitest.Theme())
			componenttest.AssertFits(t, rendered, width)
			tuitest.Golden(t, tc.name, rendered)
		})
	}

	t.Run("ascii", func(t *testing.T) {
		t.Parallel()

		tuitest.Golden(t, "welcome_cloud_ascii", login.Welcome(tuitest.ASCIITheme(), login.ModeCloud, width))
	})
}

// TestASCIIThemeDrawsOnlyASCII guards the ASCII glyph set: the goldens
// rendered with it must not hold a single non-ASCII rune.
func TestASCIIThemeDrawsOnlyASCII(t *testing.T) {
	t.Parallel()

	componenttest.AssertASCIIGoldens(t)
}
