package contexts

import (
	"strings"
	"time"

	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/keyvalue"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/layout"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/status"
	"github.com/spechtlabs/unifi-cli/pkg/tui/format"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// expiryLayout is how the expiry of an API key is shown.
const expiryLayout = "2 January 2006"

// unknownWidth is the width long text wraps at when the terminal's width is
// unknown, the same as for errors.
const unknownWidth = 100

// Detail is everything known about one context.
type Detail struct {
	// Name is the context's name.
	Name string `json:"name" yaml:"name"`

	// Current reports whether commands use the context by default.
	Current bool `json:"current" yaml:"current"`

	// Site is the context's default site.
	Site string `json:"site" yaml:"site"`

	// Account is the account the context authenticates with.
	Account config.Account `json:"account" yaml:"account"`

	// Controller is the controller the context talks to.
	Controller config.Controller `json:"controller" yaml:"controller"`

	// CredentialStore names the backend holding the account's API key,
	// empty when no key is stored.
	CredentialStore string `json:"credentialStore" yaml:"credentialStore"`

	// Check is the outcome of the connectivity check, nil when it was
	// skipped with --offline.
	Check *Check `json:"check,omitempty" yaml:"check,omitempty"`

	// Now is the current time, for telling an expired API key from a valid
	// one. The zero time shows every expiry as upcoming.
	Now time.Time `json:"-" yaml:"-"`
}

// Check is the outcome of asking the controller for its version and sites.
type Check struct {
	// Reachable reports whether the controller answered and accepted the
	// API key.
	Reachable bool `json:"reachable" yaml:"reachable"`

	// Version is the UniFi Network version of the controller.
	Version string `json:"version,omitempty" yaml:"version,omitempty"`

	// Sites lists the names of the controller's sites.
	Sites []string `json:"sites,omitempty" yaml:"sites,omitempty"`

	// Problem says what went wrong when the controller is not reachable.
	Problem string `json:"problem,omitempty" yaml:"problem,omitempty"`

	// Advice tells how to resolve the problem.
	Advice []string `json:"advice,omitempty" yaml:"advice,omitempty"`

	// Causes is the chain of failures behind the problem, outermost first.
	Causes []string `json:"causes,omitempty" yaml:"causes,omitempty"`
}

// Describe renders the detail view of a context.
func Describe(describeTheme theme.Theme, detail Detail, width int) string {
	badges := []string{describeTheme.Title().Render(detail.Name)}
	if detail.Current {
		badges = append(badges, status.Text(describeTheme, "current", theme.TonePrimary))
	}

	badges = append(badges, checkBadge(describeTheme, detail.Check))

	sections := []keyvalue.Section{
		{Title: "Context", Pairs: []keyvalue.Pair{
			keyvalue.Item("Name", detail.Name),
			keyvalue.Item("Default site", detail.Site),
		}},
		{Title: "Account", Pairs: accountPairs(detail)},
		{Title: "Controller", Pairs: controllerPairs(detail)},
	}

	if detail.Check != nil && detail.Check.Reachable {
		sections = append(sections, keyvalue.Section{Title: "Connectivity", Pairs: []keyvalue.Pair{
			keyvalue.Toned("Status", "reachable", theme.ToneSuccess),
			keyvalue.Item("UniFi Network", detail.Check.Version),
			keyvalue.Item("Sites", strings.Join(markDefault(detail.Check.Sites, detail.Site), "\n")),
		}})
	}

	blocks := []string{
		layout.Flow(width, 2, badges...),
		keyvalue.New(describeTheme, keyvalue.WithSections(sections...)).Render(width),
	}

	if detail.Check != nil && !detail.Check.Reachable {
		blocks = append(blocks, notice.New(describeTheme,
			notice.WithKind(notice.KindError),
			notice.WithMessage(detail.Check.Problem),
			notice.WithAdvice(detail.Check.Advice...),
			notice.WithCauses(detail.Check.Causes...),
		).Render(problemWidth(width)))
	}

	return layout.Rows(1, blocks...)
}

// problemWidth is the width the failed check wraps at: the terminal's, or
// the width errors wrap at when the output is not a terminal.
func problemWidth(width int) int {
	if width > 0 {
		return width
	}

	return unknownWidth
}

// checkBadge summarizes the connectivity check next to the title.
func checkBadge(describeTheme theme.Theme, check *Check) string {
	switch {
	case check == nil:
		return status.Text(describeTheme, "not checked", theme.ToneMuted)
	case check.Reachable:
		return status.Text(describeTheme, "reachable", theme.ToneSuccess)
	}

	return status.Text(describeTheme, "unreachable", theme.ToneDanger)
}

// accountPairs describes the account and where its key is kept.
func accountPairs(detail Detail) []keyvalue.Pair {
	pairs := []keyvalue.Pair{
		keyvalue.Item("Name", detail.Account.Name),
		keyvalue.Item("Type", accountKind(detail.Account.Type)),
	}

	if detail.Account.Email != "" {
		pairs = append(pairs, keyvalue.Item("E-mail", detail.Account.Email))
	}

	if detail.CredentialStore == "" {
		return append(pairs, keyvalue.Toned("API key", "not stored: sign in again with `unifi login`", theme.ToneDanger))
	}

	// A key the sign-in created is known by its name and expiry; where it is
	// stored moves to a line of its own.
	if created, tone := createdKey(detail); created != "" {
		return append(pairs,
			keyvalue.Toned("API key", created, tone),
			keyvalue.Item("Key storage", "the "+detail.CredentialStore+" credential store"),
		)
	}

	return append(pairs, keyvalue.Item("API key", "stored in the "+detail.CredentialStore+" credential store"))
}

// createdKey describes the API key `unifi login --sso` created, as in
// "unifi-cli (laptop) · created by sign-in · expires 14 March 2027". It
// returns "" for a key the user brought, about which nothing is recorded.
func createdKey(detail Detail) (string, theme.Tone) {
	account := detail.Account
	if !account.CreatedBySSO || account.KeyName == "" {
		return "", theme.ToneText
	}

	parts := []string{account.KeyName, "created by sign-in"}
	tone := theme.ToneText

	switch {
	case account.KeyExpiresAt == nil:
		parts = append(parts, "does not expire")
	case !detail.Now.IsZero() && !account.KeyExpiresAt.After(detail.Now):
		parts = append(parts, "expired "+account.KeyExpiresAt.UTC().Format(expiryLayout))
		tone = theme.ToneDanger
	default:
		parts = append(parts, "expires "+account.KeyExpiresAt.UTC().Format(expiryLayout))
	}

	return strings.Join(parts, " · "), tone
}

// accountKind explains an account type.
func accountKind(accountType config.AccountType) string {
	switch accountType {
	case config.AccountCloud:
		return "cloud (Site Manager API key, through unifi.ui.com)"
	case config.AccountLocal:
		return "local (API key of the controller, direct connection)"
	}

	return string(accountType)
}

// controllerPairs describes how the controller is reached.
func controllerPairs(detail Detail) []keyvalue.Pair {
	controller := detail.Controller
	pairs := []keyvalue.Pair{keyvalue.Item("Name", controller.Name)}

	if controller.ConsoleID != "" {
		pairs = append(pairs, keyvalue.Item("Console ID", controller.ConsoleID))
	}

	if controller.Address != "" || controller.ConsoleID == "" {
		pairs = append(pairs, keyvalue.Item("Address", controller.Address))
	}

	if controller.CloudAddress != "" {
		pairs = append(pairs, keyvalue.Item("Cloud address", controller.CloudAddress))
	}

	// A cloud controller is reached through unifi.ui.com, which is always
	// verified with the system's authorities; a TLS line only says something
	// when the cloud address is overridden with settings of its own.
	if detail.Account.Type != config.AccountLocal && !controller.InsecureSkipTLSVerify && controller.CAFile == "" {
		return pairs
	}

	switch {
	case controller.InsecureSkipTLSVerify:
		pairs = append(pairs, keyvalue.Toned("TLS", "certificate is not verified", theme.ToneWarning))
	case controller.CAFile != "":
		pairs = append(pairs, keyvalue.Item("TLS", "verified with "+controller.CAFile))
	default:
		pairs = append(pairs, keyvalue.Item("TLS", "verified with the system's certificate authorities"))
	}

	return pairs
}

// markDefault appends a marker to the context's default site.
func markDefault(sites []string, defaultSite string) []string {
	marked := make([]string, 0, len(sites))

	for _, site := range sites {
		if defaultSite != "" && strings.EqualFold(site, defaultSite) {
			site += " (default)"
		}

		marked = append(marked, site)
	}

	if len(marked) == 0 {
		return []string{format.Placeholder}
	}

	return marked
}
