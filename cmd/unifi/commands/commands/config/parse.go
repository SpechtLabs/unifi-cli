package config

import (
	"bytes"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.yaml.in/yaml/v4"

	"github.com/spechtlabs/unifi-cli/internal/app"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
)

// parse decodes and validates the bytes of a configuration file the way the
// configuration store does on load, and additionally checks every preference
// value, so `unifi config edit` rejects a file the next command would choke
// on.
func parse(application *app.App, data []byte) (appconfig.File, humane.Error) {
	var file appconfig.File

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	if decodeErr := decoder.Decode(&file); decodeErr != nil && len(bytes.TrimSpace(data)) > 0 {
		return appconfig.File{}, humane.Wrap(decodeErr, "The configuration is not valid YAML for unifi-cli.",
			"Fix the reported line; field names are case-sensitive.",
			"Print the schema with `unifi config schema config`.")
	}

	if validateErr := file.Validate(); validateErr != nil {
		return appconfig.File{}, validateErr
	}

	file = file.WithDefaults()

	for _, entry := range preferences() {
		value := entry.read(file.Preferences)
		if value == "" {
			continue
		}

		if _, valueErr := entry.validate(application, value); valueErr != nil {
			return appconfig.File{}, valueErr
		}
	}

	if file.CurrentContext != "" {
		if _, resolveErr := file.Resolve(""); resolveErr != nil {
			return appconfig.File{}, resolveErr
		}
	}

	return file, nil
}
