package config

import "time"

// KindConfig is the kind of the configuration file.
const KindConfig = "Config"

// AccountType tells how an account authenticates.
type AccountType string

const (
	// AccountCloud is a UI account using a Site Manager API key; it reaches
	// consoles through unifi.ui.com.
	AccountCloud AccountType = "cloud"

	// AccountLocal is an API key created on one controller; it reaches that
	// controller directly on the local network.
	AccountLocal AccountType = "local"
)

// ColorScheme selects the dark or light variant of the theme.
type ColorScheme string

// The color scheme settings.
const (
	SchemeAuto  ColorScheme = "auto"
	SchemeDark  ColorScheme = "dark"
	SchemeLight ColorScheme = "light"
)

// File is the content of config.yaml.
type File struct {
	// APIVersion is the file format version.
	APIVersion string `json:"apiVersion" yaml:"apiVersion" jsonschema:"enum=unifi.specht-labs.de/v1alpha1" jsonschema_description:"File format version."`

	// Kind is always "Config".
	Kind string `json:"kind" yaml:"kind" jsonschema:"enum=Config" jsonschema_description:"Always Config."`

	// CurrentContext names the context commands use by default.
	CurrentContext string `json:"currentContext,omitempty" yaml:"currentContext,omitempty" jsonschema_description:"Name of the context commands use when --context is not given."`

	// Accounts lists the credentials identities. The secrets themselves live
	// in the OS keychain, never in this file.
	Accounts []Account `json:"accounts,omitempty" yaml:"accounts,omitempty" jsonschema_description:"Identities unifi-cli can authenticate as. Secrets are kept in the OS keychain, never in this file."`

	// Controllers lists the UniFi consoles and controllers.
	Controllers []Controller `json:"controllers,omitempty" yaml:"controllers,omitempty" jsonschema_description:"UniFi consoles and self-hosted controllers."`

	// Contexts lists the named combinations of account, controller and site.
	Contexts []Context `json:"contexts,omitempty" yaml:"contexts,omitempty" jsonschema_description:"Named combinations of an account, a controller and a default site."`

	// Preferences holds the user's presentation preferences.
	Preferences Preferences `json:"preferences,omitempty" yaml:"preferences,omitempty" jsonschema_description:"Presentation and behavior preferences."`
}

// Account is one identity.
type Account struct {
	// Name is the account's name in this file.
	Name string `json:"name" yaml:"name" jsonschema_description:"Name of the account in this file."`

	// Type tells how the account authenticates.
	Type AccountType `json:"type" yaml:"type" jsonschema:"enum=cloud,enum=local" jsonschema_description:"cloud: a UI account with a Site Manager API key. local: an API key created on one controller."`

	// Email is the UI account's e-mail address, informational.
	Email string `json:"email,omitempty" yaml:"email,omitempty" jsonschema_description:"E-mail address of the UI account, informational."`

	// KeyID identifies the account's API key in the UI account. It is set
	// when `unifi login --sso` created the key, so that `unifi logout` can
	// revoke it. It is not a secret: the key itself lives in the keychain.
	KeyID string `json:"keyId,omitempty" yaml:"keyId,omitempty" jsonschema_description:"Identifier of the API key in the UI account, recorded when unifi login --sso created it so that unifi logout can revoke it. Not a secret."`

	// KeyName is the label of the API key in the UI account.
	KeyName string `json:"keyName,omitempty" yaml:"keyName,omitempty" jsonschema_description:"Label of the API key in the UI account."`

	// CreatedBySSO reports that `unifi login --sso` created the API key,
	// rather than the user pasting one they created themselves.
	CreatedBySSO bool `json:"createdBySso,omitempty" yaml:"createdBySso,omitempty" jsonschema_description:"Whether unifi login --sso created the API key."`

	// KeyExpiresAt is when the API key stops working. Nil when unknown or
	// when the key never expires.
	KeyExpiresAt *time.Time `json:"keyExpiresAt,omitempty" yaml:"keyExpiresAt,omitempty" jsonschema_description:"When the API key stops working. Absent when unknown or when the key never expires."`
}

// Controller is one UniFi console or self-hosted controller.
type Controller struct {
	// Name is the controller's name in this file.
	Name string `json:"name" yaml:"name" jsonschema_description:"Name of the controller in this file."`

	// Address is the controller's URL on the local network, for example
	// https://unifi.local or https://192.168.1.1. Used by local accounts.
	Address string `json:"address,omitempty" yaml:"address,omitempty" jsonschema_description:"URL of the controller on the local network, such as https://unifi.local. Used by local accounts."`

	// ConsoleID is the console's identifier at unifi.ui.com. Used by cloud
	// accounts to reach the console through the cloud connector.
	ConsoleID string `json:"consoleId,omitempty" yaml:"consoleId,omitempty" jsonschema_description:"Console identifier at unifi.ui.com. Used by cloud accounts."`

	// CloudAddress overrides the Site Manager API URL, for testing.
	CloudAddress string `json:"cloudAddress,omitempty" yaml:"cloudAddress,omitempty" jsonschema_description:"Overrides the Site Manager API URL (https://api.ui.com). Only needed for testing."`

	// InsecureSkipTLSVerify disables TLS certificate verification. Consoles
	// ship with a self-signed certificate, so local access usually needs
	// this or CAFile.
	InsecureSkipTLSVerify bool `json:"insecureSkipTlsVerify,omitempty" yaml:"insecureSkipTlsVerify,omitempty" jsonschema_description:"Skip TLS certificate verification. Consoles ship with a self-signed certificate; prefer caFile where possible."`

	// CAFile is a PEM file with the certificate authority (or the
	// self-signed certificate) of the controller.
	CAFile string `json:"caFile,omitempty" yaml:"caFile,omitempty" jsonschema_description:"PEM file with the certificate authority or self-signed certificate of the controller."`
}

// Context names a combination of account, controller and default site.
type Context struct {
	// Name is the context's name.
	Name string `json:"name" yaml:"name" jsonschema_description:"Name of the context."`

	// Account names the account to authenticate with.
	Account string `json:"account" yaml:"account" jsonschema_description:"Account to authenticate with."`

	// Controller names the controller to talk to.
	Controller string `json:"controller" yaml:"controller" jsonschema_description:"Controller to talk to."`

	// Site names the default site. Empty selects the controller's only
	// site, or its site named "Default".
	Site string `json:"site,omitempty" yaml:"site,omitempty" jsonschema_description:"Default site. Empty selects the controller's only site, or the one named Default."`
}

// Preferences holds presentation and behavior preferences.
type Preferences struct {
	// Theme names the theme: a built-in one or a file in the themes
	// directory.
	Theme string `json:"theme,omitempty" yaml:"theme,omitempty" jsonschema_description:"Theme name: a built-in theme or <name>.yaml in the themes directory."`

	// ColorScheme selects the theme variant.
	ColorScheme ColorScheme `json:"colorScheme,omitempty" yaml:"colorScheme,omitempty" jsonschema:"enum=auto,enum=dark,enum=light" jsonschema_description:"Theme variant. auto detects the terminal background."`

	// Glyphs overrides the theme's glyph set: unicode or ascii.
	Glyphs string `json:"glyphs,omitempty" yaml:"glyphs,omitempty" jsonschema:"enum=unicode,enum=ascii" jsonschema_description:"Overrides the theme's glyph set."`

	// Output is the default output format.
	Output string `json:"output,omitempty" yaml:"output,omitempty" jsonschema:"enum=text,enum=wide,enum=json,enum=yaml" jsonschema_description:"Default output format."`

	// Dashboard configures the dashboard's widgets.
	Dashboard Dashboard `json:"dashboard,omitempty" yaml:"dashboard,omitempty" jsonschema_description:"Layout of the dashboard."`

	// Log configures the application log.
	Log Log `json:"log,omitempty" yaml:"log,omitempty" jsonschema_description:"Application log settings."`

	// Telemetry configures OpenTelemetry tracing of API calls.
	Telemetry Telemetry `json:"telemetry,omitempty" yaml:"telemetry,omitempty" jsonschema_description:"OpenTelemetry tracing of API calls. Off unless an endpoint is set."`

	// Prompt configures the shell prompt segment.
	Prompt Prompt `json:"prompt,omitempty" yaml:"prompt,omitempty" jsonschema_description:"Shell prompt segment printed by unifi prompt."`
}

// Dashboard is the layout of the dashboard: rows of widgets, in the spirit of
// oh-my-posh blocks and segments.
type Dashboard struct {
	// Refresh is the interval between data refreshes, such as "5s".
	Refresh string `json:"refresh,omitempty" yaml:"refresh,omitempty" jsonschema_description:"Interval between refreshes as a Go duration such as 5s."`

	// Rows lists the rows from top to bottom.
	Rows []DashboardRow `json:"rows,omitempty" yaml:"rows,omitempty" jsonschema_description:"Rows of widgets from top to bottom."`
}

// DashboardRow is one row of widgets.
type DashboardRow struct {
	// Height is the row's height in terminal lines. Zero lets the widgets
	// choose.
	Height int `json:"height,omitempty" yaml:"height,omitempty" jsonschema_description:"Row height in terminal lines. 0 lets the widgets choose."`

	// Widgets lists the widgets from left to right.
	Widgets []Widget `json:"widgets" yaml:"widgets" jsonschema_description:"Widgets from left to right."`
}

// Widget is one dashboard widget.
type Widget struct {
	// Type selects the widget, for example "traffic" or "top-clients".
	Type string `json:"type" yaml:"type" jsonschema_description:"Widget type. List the available types with unifi dashboard --list-widgets."`

	// Title overrides the widget's title.
	Title string `json:"title,omitempty" yaml:"title,omitempty" jsonschema_description:"Overrides the widget's title."`

	// Span is the widget's share of the row width relative to its
	// neighbors. Zero means 1.
	Span int `json:"span,omitempty" yaml:"span,omitempty" jsonschema_description:"Share of the row width relative to the other widgets in the row. Defaults to 1."`

	// Options holds widget-specific settings such as "limit".
	Options map[string]any `json:"options,omitempty" yaml:"options,omitempty" jsonschema_description:"Widget-specific settings, such as limit."`
}

// Log configures the application log.
type Log struct {
	// Level is the minimum level written: debug, info, warn or error.
	Level string `json:"level,omitempty" yaml:"level,omitempty" jsonschema:"enum=debug,enum=info,enum=warn,enum=error" jsonschema_description:"Minimum level written to the log file."`
}

// Telemetry configures OpenTelemetry tracing.
type Telemetry struct {
	// OTLPEndpoint is the OTLP/HTTP endpoint traces are exported to.
	// Tracing is off while it is empty.
	OTLPEndpoint string `json:"otlpEndpoint,omitempty" yaml:"otlpEndpoint,omitempty" jsonschema_description:"OTLP/HTTP endpoint for traces, such as http://localhost:4318. Tracing is off while empty."`
}

// Prompt configures the shell prompt segment.
type Prompt struct {
	// Format is a template of the segment. The placeholders {context},
	// {site}, {controller} and {account} are replaced.
	Format string `json:"format,omitempty" yaml:"format,omitempty" jsonschema_description:"Template of the prompt segment with the placeholders {context}, {site}, {controller} and {account}."`
}
