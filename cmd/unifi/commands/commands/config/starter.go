package config

import (
	"bytes"
	"strings"

	"go.yaml.in/yaml/v4"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
)

// starterIndent is the indentation of one nesting level in the starter
// configuration.
const starterIndent = 2

// starter renders a configuration with a comment on every setting. The
// values come from file, so rewriting an existing configuration keeps what
// the user set up; a fresh installation gets the defaults.
func starter(file appconfig.File) string {
	file = file.WithDefaults()

	return topology(file) + preferenceBlock(file.Preferences)
}

// topology renders the header and the accounts, controllers and contexts.
func topology(file appconfig.File) string {
	var document strings.Builder

	document.WriteString("# yaml-language-server: $schema=" + appconfig.SchemaURL + "\n")
	document.WriteString(`# unifi-cli configuration.
#
# Manage it with ` + "`unifi ctx`, `unifi config set` and `unifi config edit`" + `, or edit it
# by hand. API keys are never stored here: they live in the OS keychain, or
# in the credentials file next to this one on machines without a keychain.
# Print the JSON schema of this file with ` + "`unifi config schema config`" + `.
apiVersion: ` + api.ConfigAPIVersion + `
kind: ` + appconfig.KindConfig + `

# The context commands use when --context is not given.
# Switch it with ` + "`unifi ctx use <name>`" + `.
`)
	document.WriteString(optional("currentContext", file.CurrentContext, "home", 0))

	document.WriteString(`
# Identities unifi-cli can authenticate as. ` + "`unifi login`" + ` creates them.
#   cloud: a UI account with a Site Manager API key (unifi.ui.com)
#   local: an API key created on one controller
`)
	document.WriteString(list("accounts", file.Accounts, len(file.Accounts) == 0, `# accounts:
#   - name: me
#     type: cloud
#     email: me@example.com
`))

	document.WriteString(`
# UniFi consoles and self-hosted controllers. Cloud accounts reach a console
# by its consoleId; local accounts by its address on the network.
`)
	document.WriteString(list("controllers", file.Controllers, len(file.Controllers) == 0, `# controllers:
#   - name: udm
#     consoleId: 0123456789ABCDEF
#   - name: udm-local
#     address: https://192.168.1.1
#     insecureSkipTlsVerify: true   # consoles ship a self-signed certificate
#     # caFile: ~/.config/unifi-cli/udm.pem
`))

	document.WriteString(`
# Named combinations of an account, a controller and a default site.
`)
	document.WriteString(list("contexts", file.Contexts, len(file.Contexts) == 0, `# contexts:
#   - name: home
#     account: me
#     controller: udm
#     site: Default
`))

	return document.String()
}

// preferenceBlock renders the commented preferences.
func preferenceBlock(preferences appconfig.Preferences) string {
	var document strings.Builder

	document.WriteString(`
preferences:
  # Theme: a built-in one (` + "`unifi theme get`" + `) or <name>.yaml in the themes
  # directory. Try them with ` + "`unifi theme preview --all`" + `.
  theme: ` + scalar(preferences.Theme) + `

  # Theme variant: auto (detect the terminal background), dark or light.
  colorScheme: ` + scalar(string(preferences.ColorScheme)) + `

  # Glyph set overriding the theme's: unicode or ascii. Leave it out to let
  # the theme decide.
`)
	document.WriteString(optional("glyphs", preferences.Glyphs, "ascii", starterIndent))

	document.WriteString(`
  # Default output format: text, wide, json or yaml.
  output: ` + scalar(preferences.Output) + `

  # Application log, written to the file shown by ` + "`unifi config path`" + `.
  log:
    # Minimum level written: debug, info, warn or error.
    level: ` + scalar(preferences.Log.Level) + `

  # OpenTelemetry tracing of API calls. Off unless an endpoint is set.
  telemetry:
`)
	document.WriteString(optional("otlpEndpoint", preferences.Telemetry.OTLPEndpoint, "http://localhost:4318", 2*starterIndent))

	document.WriteString(`
  # Shell prompt segment printed by ` + "`unifi prompt`" + `. Placeholders: {context},
  # {site}, {controller} and {account}. Set it up with ` + "`unifi prompt init`" + `.
  prompt:
    format: ` + scalar(preferences.Prompt.Format) + `

  # Layout of ` + "`unifi dashboard`" + `: rows of widgets from top to bottom.
  #   height  row height in terminal lines; leave it out to let widgets choose
  #   span    a widget's share of the row width relative to its neighbors
  #   title   overrides a widget's title
  #   options widget-specific settings, such as limit
  # List the widget types with ` + "`unifi dashboard --list-widgets`" + `.
  dashboard:
    # Interval between refreshes, as a duration such as 5s or 1m.
    refresh: ` + scalar(preferences.Dashboard.Refresh) + `
`)
	document.WriteString(indent(block("rows", preferences.Dashboard.Rows), 2*starterIndent))

	return document.String()
}

// optional renders `key: value`, or a commented example when the value is
// empty, indented by margin cells.
func optional(key, value, example string, margin int) string {
	prefix := strings.Repeat(" ", margin)
	if value == "" {
		return prefix + "# " + key + ": " + scalar(example) + "\n"
	}

	return prefix + key + ": " + scalar(value) + "\n"
}

// list renders a top-level list, or the commented example when it is empty.
func list(key string, value any, empty bool, example string) string {
	if empty {
		return example
	}

	return block(key, value)
}

// block renders `key:` followed by value as YAML.
func block(key string, value any) string {
	var encoded bytes.Buffer

	// The line width is unlimited so that a long value is never folded.
	encoder, encoderErr := yaml.NewDumper(&encoded, yaml.WithV3Defaults(), yaml.WithIndent(starterIndent), yaml.WithLineWidth(-1))
	if encoderErr != nil {
		return "# " + key + " could not be rendered: " + encoderErr.Error() + "\n"
	}

	if encodeErr := encoder.Dump(map[string]any{key: value}); encodeErr != nil {
		return "# " + key + " could not be rendered: " + encodeErr.Error() + "\n"
	}

	_ = encoder.Close()

	return encoded.String()
}

// scalar renders a string as a YAML scalar, quoted when it has to be.
func scalar(value string) string {
	encoded, encodeErr := yaml.Marshal(value)
	if encodeErr != nil {
		return `""`
	}

	return strings.TrimSpace(string(encoded))
}

// indent shifts every non-empty line of a block right by margin cells.
func indent(text string, margin int) string {
	prefix := strings.Repeat(" ", margin)
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")

	for index, line := range lines {
		if line != "" {
			lines[index] = prefix + line
		}
	}

	return strings.Join(lines, "\n") + "\n"
}
