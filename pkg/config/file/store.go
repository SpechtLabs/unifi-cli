// Package file stores the configuration as a YAML file, by default
// ~/.config/unifi-cli/config.yaml.
package file

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.yaml.in/yaml/v4"

	"github.com/spechtlabs/unifi-cli/pkg/config"
)

// header is written at the top of the file so editors with a YAML language
// server validate and complete it against the schema.
const header = "# yaml-language-server: $schema=" + config.SchemaURL + "\n" +
	"# unifi-cli configuration. Manage it with `unifi ctx` and `unifi config`, or edit it by hand.\n"

// Store is a config.Store backed by one YAML file.
type Store struct {
	path string
}

var _ config.Store = (*Store)(nil)

// New returns a store for the file at path.
func New(path string) *Store {
	return &Store{path: path}
}

// Location returns the file's path.
func (store *Store) Location() string {
	return store.path
}

// Load reads the file. A missing file loads as the default configuration.
func (store *Store) Load(ctx context.Context) (config.File, humane.Error) {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return config.File{}, humane.Wrap(ctxErr, "Loading the configuration was canceled.", "Run the command again.")
	}

	data, readErr := os.ReadFile(store.path)
	if errors.Is(readErr, fs.ErrNotExist) {
		return config.Default(), nil
	}

	if readErr != nil {
		return config.File{}, humane.Wrap(readErr, fmt.Sprintf("The configuration file %q could not be read.", store.path),
			"Check the file's permissions.",
			fmt.Sprintf("Point unifi-cli at another file with the %s environment variable.", config.EnvConfigFile))
	}

	var file config.File

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	if decodeErr := decoder.Decode(&file); decodeErr != nil && len(bytes.TrimSpace(data)) > 0 {
		return config.File{}, humane.Wrap(decodeErr, fmt.Sprintf("The configuration file %q is not valid.", store.path),
			"Fix the reported line; field names are case-sensitive.",
			"Print the schema with `unifi config schema config` and validate the file against it.",
			"Move the file away to start from a fresh configuration.")
	}

	if validateErr := file.Validate(); validateErr != nil {
		return config.File{}, humane.Wrap(validateErr, fmt.Sprintf("The configuration file %q is inconsistent.", store.path),
			"Edit the file to fix the reported problem.")
	}

	return file.WithDefaults(), nil
}

// Save writes the file atomically with owner-only permissions.
func (store *Store) Save(ctx context.Context, file config.File) humane.Error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return humane.Wrap(ctxErr, "Saving the configuration was canceled.", "Run the command again.")
	}

	var body bytes.Buffer

	body.WriteString(header)

	// The line width is unlimited so that a long value is never folded.
	encoder, encoderErr := yaml.NewDumper(&body, yaml.WithV3Defaults(), yaml.WithIndent(2), yaml.WithLineWidth(-1))
	if encoderErr != nil {
		return humane.Wrap(encoderErr, "The configuration could not be encoded.", "Report this as a unifi-cli bug.")
	}

	if encodeErr := encoder.Dump(file.WithDefaults()); encodeErr != nil {
		return humane.Wrap(encodeErr, "The configuration could not be encoded.", "Report this as a unifi-cli bug.")
	}

	directory := filepath.Dir(store.path)
	if mkdirErr := os.MkdirAll(directory, 0o700); mkdirErr != nil {
		return humane.Wrap(mkdirErr, fmt.Sprintf("The configuration directory %q could not be created.", directory),
			"Check the permissions of the parent directory.")
	}

	temporary, createErr := os.CreateTemp(directory, ".config-*.yaml")
	if createErr != nil {
		return humane.Wrap(createErr, fmt.Sprintf("No temporary file could be created in %q.", directory),
			"Check the directory's permissions and the free disk space.")
	}

	defer func() { _ = os.Remove(temporary.Name()) }()

	_, writeErr := temporary.Write(body.Bytes())
	closeErr := temporary.Close()

	if writeErr != nil || closeErr != nil {
		return humane.Wrap(errors.Join(writeErr, closeErr), "The configuration could not be written.",
			"Check the free disk space.")
	}

	if renameErr := os.Rename(temporary.Name(), store.path); renameErr != nil {
		return humane.Wrap(renameErr, fmt.Sprintf("The configuration file %q could not be replaced.", store.path),
			"Check the file's permissions.")
	}

	return nil
}
