package config

import api "github.com/spechtlabs/unifi-cli/api/v1alpha1"

// DefaultPromptFormat is the prompt segment used when none is configured.
const DefaultPromptFormat = "{context}"

// DefaultRefresh is the dashboard refresh interval used when none is
// configured.
const DefaultRefresh = "5s"

// Default returns the configuration of a fresh installation.
func Default() File {
	return File{
		APIVersion: api.ConfigAPIVersion,
		Kind:       KindConfig,
		Preferences: Preferences{
			Theme:       "unifi",
			ColorScheme: SchemeAuto,
			Output:      "text",
			Dashboard:   DefaultDashboard(),
			Log:         Log{Level: "info"},
			Prompt:      Prompt{Format: DefaultPromptFormat},
		},
	}
}

// DefaultDashboard returns the dashboard shown when none is configured,
// modeled on the overview of the UniFi Network console.
func DefaultDashboard() Dashboard {
	return Dashboard{
		Refresh: DefaultRefresh,
		Rows: []DashboardRow{
			{Widgets: []Widget{
				{Type: "health", Span: 1},
				{Type: "internet", Span: 1},
				{Type: "isp", Span: 1},
			}},
			{Height: 12, Widgets: []Widget{
				{Type: "traffic", Span: 3},
				{Type: "clients", Span: 2},
			}},
			{Widgets: []Widget{
				{Type: "top-clients", Span: 1, Options: map[string]any{"limit": 6}},
				{Type: "top-aps", Span: 1, Options: map[string]any{"limit": 6}},
				{Type: "air-view", Span: 1},
			}},
			{Widgets: []Widget{
				{Type: "devices", Span: 3},
				{Type: "events", Span: 2},
			}},
		},
	}
}

// withDefaults fills the preferences a file leaves empty.
func (file File) withDefaults() File {
	defaults := Default()

	if file.APIVersion == "" {
		file.APIVersion = defaults.APIVersion
	}

	if file.Kind == "" {
		file.Kind = defaults.Kind
	}

	if file.Preferences.Theme == "" {
		file.Preferences.Theme = defaults.Preferences.Theme
	}

	if file.Preferences.ColorScheme == "" {
		file.Preferences.ColorScheme = defaults.Preferences.ColorScheme
	}

	if file.Preferences.Output == "" {
		file.Preferences.Output = defaults.Preferences.Output
	}

	if file.Preferences.Log.Level == "" {
		file.Preferences.Log.Level = defaults.Preferences.Log.Level
	}

	if file.Preferences.Prompt.Format == "" {
		file.Preferences.Prompt.Format = defaults.Preferences.Prompt.Format
	}

	if file.Preferences.Dashboard.Refresh == "" {
		file.Preferences.Dashboard.Refresh = defaults.Preferences.Dashboard.Refresh
	}

	if len(file.Preferences.Dashboard.Rows) == 0 {
		file.Preferences.Dashboard.Rows = defaults.Preferences.Dashboard.Rows
	}

	return file
}

// WithDefaults returns the file with every empty preference filled from
// Default(), so readers never handle missing values.
func (file File) WithDefaults() File {
	return file.withDefaults()
}
