package config

import (
	"encoding/json"

	"github.com/invopop/jsonschema"
	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// The published locations of the schemas, referenced from generated files so
// editors offer completion and validation.
const (
	// SchemaURL is the URL of the configuration schema.
	SchemaURL = "https://unifi-cli.specht-labs.de/schema/config.schema.json"

	// ThemeSchemaURL is the URL of the theme schema.
	ThemeSchemaURL = "https://unifi-cli.specht-labs.de/schema/theme.schema.json"
)

// Schema returns the JSON schema of config.yaml.
func Schema() ([]byte, humane.Error) {
	return reflectSchema(&File{}, SchemaURL, "unifi-cli configuration",
		"Configuration of unifi-cli: accounts, controllers, contexts and preferences.")
}

// ThemeSchema returns the JSON schema of a theme file.
func ThemeSchema() ([]byte, humane.Error) {
	return reflectSchema(&theme.Definition{}, ThemeSchemaURL, "unifi-cli theme",
		"A unifi-cli theme: a palette and the semantic tokens for dark and light terminals.")
}

// reflectSchema derives a schema from a Go value's type.
func reflectSchema(value any, id, title, description string) ([]byte, humane.Error) {
	reflector := jsonschema.Reflector{DoNotReference: false, ExpandedStruct: true}

	schema := reflector.Reflect(value)
	schema.ID = jsonschema.ID(id)
	schema.Title = title
	schema.Description = description

	encoded, encodeErr := json.MarshalIndent(schema, "", "  ")
	if encodeErr != nil {
		return nil, humane.Wrap(encodeErr, "The schema could not be generated.", "Report this as a unifi-cli bug.")
	}

	return append(encoded, '\n'), nil
}
