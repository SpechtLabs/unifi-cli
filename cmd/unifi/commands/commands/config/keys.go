package config

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/internal/app"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/logging"
	"github.com/spechtlabs/unifi-cli/pkg/output"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// preference describes one preference `get` and `set` understand.
type preference struct {
	// key is the dotted key, such as "log.level".
	key string

	// description says what the preference controls.
	description string

	// values lists the accepted values of an enumerated preference; nil for
	// free-form ones.
	values func(application *app.App) []string

	// clearable reports whether the empty value is accepted, which switches
	// the preference off.
	clearable bool

	// read returns the preference's current value.
	read func(preferences appconfig.Preferences) string

	// write stores a validated value.
	write func(preferences *appconfig.Preferences, value string)

	// check validates a free-form value; nil when values is enough.
	check func(value string) humane.Error
}

// preferences returns the preference keys in display order.
func preferences() []preference {
	return []preference{
		{
			key:         "theme",
			description: "Theme to render with",
			values:      themeNames,
			read:        func(preferences appconfig.Preferences) string { return preferences.Theme },
			write:       func(preferences *appconfig.Preferences, value string) { preferences.Theme = value },
		},
		{
			key:         "colorScheme",
			description: "Theme variant: auto detects the terminal background",
			values:      fixedValues(string(appconfig.SchemeAuto), string(appconfig.SchemeDark), string(appconfig.SchemeLight)),
			read:        func(preferences appconfig.Preferences) string { return string(preferences.ColorScheme) },
			write: func(preferences *appconfig.Preferences, value string) {
				preferences.ColorScheme = appconfig.ColorScheme(value)
			},
		},
		{
			key:         "output",
			description: "Default output format",
			values:      fixedValues(output.Formats()...),
			read:        func(preferences appconfig.Preferences) string { return preferences.Output },
			write:       func(preferences *appconfig.Preferences, value string) { preferences.Output = value },
		},
		{
			key:         "glyphs",
			description: "Glyph set overriding the theme's; empty lets the theme decide",
			values:      fixedValues(string(theme.GlyphsUnicode), string(theme.GlyphsASCII)),
			clearable:   true,
			read:        func(preferences appconfig.Preferences) string { return preferences.Glyphs },
			write:       func(preferences *appconfig.Preferences, value string) { preferences.Glyphs = value },
		},
		{
			key:         "log.level",
			description: "Minimum level written to the log file",
			values:      fixedValues(logging.Levels()...),
			read:        func(preferences appconfig.Preferences) string { return preferences.Log.Level },
			write:       func(preferences *appconfig.Preferences, value string) { preferences.Log.Level = value },
		},
		{
			key:         "telemetry.otlpEndpoint",
			description: "OTLP/HTTP endpoint for traces; empty turns tracing off",
			clearable:   true,
			check:       checkEndpoint,
			read:        func(preferences appconfig.Preferences) string { return preferences.Telemetry.OTLPEndpoint },
			write: func(preferences *appconfig.Preferences, value string) {
				preferences.Telemetry.OTLPEndpoint = value
			},
		},
		{
			key:         "prompt.format",
			description: "Prompt segment template: {context}, {site}, {controller}, {account}",
			check:       checkPromptFormat,
			read:        func(preferences appconfig.Preferences) string { return preferences.Prompt.Format },
			write:       func(preferences *appconfig.Preferences, value string) { preferences.Prompt.Format = value },
		},
		{
			key:         "dashboard.refresh",
			description: "Interval between dashboard refreshes, such as 5s",
			check:       checkRefresh,
			read:        func(preferences appconfig.Preferences) string { return preferences.Dashboard.Refresh },
			write:       func(preferences *appconfig.Preferences, value string) { preferences.Dashboard.Refresh = value },
		},
	}
}

// minRefresh is the shortest dashboard refresh interval accepted, so a typo
// cannot hammer the controller.
const minRefresh = time.Second

// preferenceKeys returns the keys in display order.
func preferenceKeys() []string {
	all := preferences()
	keys := make([]string, 0, len(all))

	for _, entry := range all {
		keys = append(keys, entry.key)
	}

	return keys
}

// preferencesPrefix is where the preferences sit in the configuration file,
// as `unifi config view` shows them.
const preferencesPrefix = "preferences."

// findPreference looks a preference up by key, ignoring case. The key may
// carry the "preferences." prefix it has in the configuration file, so that
// a path read off `unifi config view` works as it is.
func findPreference(key string) (preference, humane.Error) {
	wanted := strings.TrimSpace(key)
	if len(wanted) > len(preferencesPrefix) && strings.EqualFold(wanted[:len(preferencesPrefix)], preferencesPrefix) {
		wanted = wanted[len(preferencesPrefix):]
	}

	for _, entry := range preferences() {
		if strings.EqualFold(entry.key, wanted) {
			return entry, nil
		}
	}

	return preference{}, humane.New(fmt.Sprintf("%q is not a preference key.", key),
		fmt.Sprintf("Use one of: %s.", strings.Join(preferenceKeys(), ", ")),
		"List the preferences and their values with `unifi config get`.",
		"Edit everything else with `unifi config edit`.")
}

// validate checks a value for the preference and returns it in the spelling
// that is stored.
func (entry preference) validate(application *app.App, value string) (string, humane.Error) {
	trimmed := strings.TrimSpace(value)

	if trimmed == "" {
		if entry.clearable {
			return "", nil
		}

		return "", humane.New(fmt.Sprintf("The preference %q cannot be empty.", entry.key),
			entry.advice(application))
	}

	if entry.values != nil {
		accepted := entry.values(application)

		index := slices.IndexFunc(accepted, func(candidate string) bool { return strings.EqualFold(candidate, trimmed) })
		if index < 0 {
			return "", humane.New(fmt.Sprintf("%q is not a valid value for %q.", value, entry.key),
				entry.advice(application))
		}

		return accepted[index], nil
	}

	if entry.check != nil {
		if checkErr := entry.check(trimmed); checkErr != nil {
			return "", checkErr
		}
	}

	return trimmed, nil
}

// advice tells which values the preference accepts.
func (entry preference) advice(application *app.App) string {
	if entry.values == nil {
		return fmt.Sprintf("Set %s: %s.", entry.key, lowerFirst(entry.description))
	}

	return fmt.Sprintf("Use one of: %s.", strings.Join(entry.values(application), ", "))
}

// fixedValues returns a values function over a fixed list.
func fixedValues(values ...string) func(*app.App) []string {
	return func(*app.App) []string { return values }
}

// themeNames lists the names of the available themes.
func themeNames(application *app.App) []string {
	entries := application.ThemeCatalog().Entries()
	names := make([]string, 0, len(entries))

	for _, entry := range entries {
		names = append(names, entry.Name)
	}

	return names
}

// checkEndpoint validates an OTLP endpoint URL.
func checkEndpoint(value string) humane.Error {
	parsed, parseErr := url.Parse(value)
	if parseErr != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return humane.New(fmt.Sprintf("%q is not an OTLP/HTTP endpoint.", value),
			"Use a URL such as http://localhost:4318.",
			"Turn tracing off with `unifi config set telemetry.otlpEndpoint \"\"`.")
	}

	return nil
}

// checkRefresh validates a dashboard refresh interval.
func checkRefresh(value string) humane.Error {
	interval, parseErr := time.ParseDuration(value)
	if parseErr != nil {
		return humane.New(fmt.Sprintf("%q is not a duration.", value),
			"Use a Go duration such as 5s, 30s or 1m.")
	}

	if interval < minRefresh {
		return humane.New(fmt.Sprintf("A refresh interval of %s is too short.", value),
			fmt.Sprintf("Use %s or more, so the dashboard does not overload the controller.", minRefresh))
	}

	return nil
}

// checkPromptFormat rejects a prompt format with an unknown placeholder.
func checkPromptFormat(value string) humane.Error {
	known := []string{"context", "site", "controller", "account"}
	rest := value

	for {
		_, after, found := strings.Cut(rest, "{")
		if !found {
			return nil
		}

		name, tail, closed := strings.Cut(after, "}")
		if !closed || !slices.Contains(known, name) {
			return humane.New(fmt.Sprintf("The prompt format %q uses an unknown placeholder.", value),
				"Use the placeholders {context}, {site}, {controller} and {account}.",
				"For example: `unifi config set prompt.format '{context} · {site}'`.")
		}

		rest = tail
	}
}

// lowerFirst lowers the first letter of a description for use mid-sentence.
func lowerFirst(text string) string {
	if text == "" {
		return text
	}

	return strings.ToLower(text[:1]) + text[1:]
}
