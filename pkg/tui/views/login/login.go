// Package login renders the sign-in wizard of `unifi login`: the guidance on
// creating an API key and the summary of what was set up. The questions the
// wizard asks are the models of pkg/tui/component/prompt.
package login

import (
	"fmt"

	"github.com/spechtlabs/unifi-cli/pkg/tui/component/keyvalue"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/logo"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/table"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// The pages API keys are created on.
const (
	// CloudKeysURL is where Site Manager API keys are created.
	CloudKeysURL = "https://unifi.ui.com/settings/api-keys"

	// CloudURL is the UniFi Site Manager.
	CloudURL = "https://unifi.ui.com"
)

// Mode is the way a sign-in authenticates.
type Mode string

// The sign-in modes.
const (
	// ModeCloud signs in with a Site Manager API key.
	ModeCloud Mode = "cloud"

	// ModeLocal signs in with an API key created on one controller.
	ModeLocal Mode = "local"

	// ModeSSO signs in with the UI account's e-mail and password.
	ModeSSO Mode = "sso"
)

// Context is one context a sign-in created.
type Context struct {
	// Name is the context's name.
	Name string `json:"name" yaml:"name"`

	// Account is the account the context authenticates with.
	Account string `json:"account" yaml:"account"`

	// Controller is the controller's name in the configuration.
	Controller string `json:"controller" yaml:"controller"`

	// Target is what the controller is: the console's display name for a
	// cloud account, the address for a local one.
	Target string `json:"target" yaml:"target"`

	// Site is the context's default site.
	Site string `json:"site" yaml:"site"`

	// Current reports whether the context became the current one.
	Current bool `json:"current" yaml:"current"`
}

// Result is the outcome of a sign-in.
type Result struct {
	// Mode is how the account authenticates.
	Mode Mode `json:"mode" yaml:"mode"`

	// Account is the account's name in the configuration.
	Account string `json:"account" yaml:"account"`

	// CredentialStore names the backend that keeps the API key.
	CredentialStore string `json:"credentialStore" yaml:"credentialStore"`

	// SessionStored reports that the session of a sign-in with e-mail and
	// password was stored next to the API key, so that `unifi logout` can
	// revoke the key the sign-in created.
	SessionStored bool `json:"sessionStored" yaml:"sessionStored"`

	// Contexts lists the contexts that were created.
	Contexts []Context `json:"contexts" yaml:"contexts"`
}

// Welcome renders the opening of the interactive wizard: the logo and how to
// get the API key the wizard is about to ask for.
func Welcome(welcomeTheme theme.Theme, mode Mode, width int) string {
	banner := logo.New(welcomeTheme, logo.WithCompact(true), logo.WithTagline("Sign in to your UniFi network")).Render(width)

	return layout.Rows(1, banner, Guide(welcomeTheme, mode, width))
}

// Guide explains how to create the API key of a sign-in mode.
func Guide(guideTheme theme.Theme, mode Mode, width int) string {
	arrow := " " + guideTheme.Glyphs.ArrowRight + " "

	switch mode {
	case ModeLocal:
		return notice.New(guideTheme, notice.WithKind(notice.KindInfo),
			notice.WithMessage("You need an API key created on the console."),
			notice.WithDetails(
				"1. Open the UniFi Network application of your console in the browser.",
				"2. Go to Settings"+arrow+"Control Plane"+arrow+"Integrations.",
				"3. Create an API key and copy it. It is shown only once.",
			),
		).Render(width)
	case ModeSSO:
		return notice.New(guideTheme, notice.WithKind(notice.KindWarning),
			notice.WithMessage("Signing in with e-mail and password is experimental."),
			notice.WithDetails(
				"unifi-cli signs in to your UI account once, creates a Site Manager API key named after this machine and uses only that key afterwards.",
				"Sign-in and key creation rely on undocumented endpoints of the UI account service, which may change without notice.",
				"Your password is sent to Ubiquiti and never stored.",
			),
		).Render(width)
	case ModeCloud:
	}

	return notice.New(guideTheme, notice.WithKind(notice.KindInfo),
		notice.WithMessage("You need a Site Manager API key."),
		notice.WithDetails(
			"1. Open "+CloudURL+" and sign in with your UI account.",
			"2. Go to Settings"+arrow+"API Keys ("+CloudKeysURL+").",
			"3. Create an API key and copy it. It is shown only once.",
		),
	).Render(width)
}

// Success renders the summary of a sign-in with the next steps.
func Success(successTheme theme.Theme, result Result, width int) string {
	if len(result.Contexts) == 0 {
		return notice.Warning(successTheme, "The sign-in created no context.").Render(width)
	}

	headline := fmt.Sprintf("Signed in. %d contexts are ready.", len(result.Contexts))
	body := contextTable(successTheme, result, width)

	if len(result.Contexts) == 1 {
		created := result.Contexts[0]
		headline = fmt.Sprintf("Signed in. The context %q is ready.", created.Name)
		stored := storedPairs(result)
		pairs := make([]keyvalue.Pair, 0, len(stored)+4)
		pairs = append(pairs,
			keyvalue.Item(targetLabel(result.Mode), created.Target),
			keyvalue.Item("Site", format.OrPlaceholder(created.Site)),
			keyvalue.Item("Account", result.Account+" ("+accountType(result.Mode)+")"),
		)
		pairs = append(pairs, stored...)
		pairs = append(pairs, keyvalue.Toned("Current context", currentContext(result), theme.TonePrimary))

		body = keyvalue.New(successTheme, keyvalue.WithPairs(pairs...)).Render(width)
	}

	return layout.Rows(1,
		notice.Success(successTheme, headline).Render(width),
		body,
		notice.Info(successTheme, "Next steps",
			"unifi clients get   list the clients on the network",
			"unifi dashboard     watch the network live",
			"unifi ctx get       list and switch contexts",
		).Render(width),
	)
}

// contextTable lists the contexts of a sign-in that created several.
func contextTable(successTheme theme.Theme, result Result, width int) string {
	rows := make([][]table.Cell, 0, len(result.Contexts))

	for _, created := range result.Contexts {
		marker := ""
		if created.Current {
			marker = successTheme.Glyphs.ArrowRight
		}

		rows = append(rows, []table.Cell{
			table.Toned(marker, theme.TonePrimary),
			table.Text(created.Name),
			table.Text(created.Target),
			table.Toned(format.OrPlaceholder(created.Site), theme.ToneMuted),
		})
	}

	contexts := table.New(successTheme,
		table.WithColumns(
			table.Column{Header: ""},
			table.Column{Header: "Context", Flex: true},
			table.Column{Header: targetLabel(result.Mode), Flex: true},
			table.Column{Header: "Site", Flex: true},
		),
		table.WithRows(rows...),
	).Render(width)

	stored := keyvalue.New(successTheme, keyvalue.WithPairs(append(
		[]keyvalue.Pair{keyvalue.Item("Account", result.Account+" ("+accountType(result.Mode)+")")},
		storedPairs(result)...,
	)...)).Render(width)

	return layout.Rows(1, contexts, stored)
}

// currentContext names the context commands now use by default.
func currentContext(result Result) string {
	for _, created := range result.Contexts {
		if created.Current {
			return created.Name
		}
	}

	return "unchanged"
}

// targetLabel names what a context of a mode points at.
func targetLabel(mode Mode) string {
	if mode == ModeLocal {
		return "Controller"
	}

	return "Console"
}

// accountType names the account type a mode creates.
func accountType(mode Mode) string {
	if mode == ModeLocal {
		return "local"
	}

	return "cloud"
}

// storedPairs tells what the sign-in put into the credential store: the API
// key, and the UI session when one was kept for revoking the key later.
func storedPairs(result Result) []keyvalue.Pair {
	pairs := []keyvalue.Pair{keyvalue.Item("API key", "stored in the "+result.CredentialStore+" credential store")}

	if result.SessionStored {
		pairs = append(pairs, keyvalue.Item("UI session", "stored with the key, so that `unifi logout` can revoke it"))
	}

	return pairs
}
