package manifest

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// StdinPath is the path that selects standard input.
const StdinPath = "-"

// Sources describes where manifests are read from.
type Sources struct {
	// Paths lists files, directories and StdinPath.
	Paths []string

	// Recursive descends into the subdirectories of a directory.
	Recursive bool

	// Stdin is read for StdinPath.
	Stdin io.Reader
}

// ReadSources decodes the manifests of every source in the given order.
// Directories contribute their .yaml, .yml and .json files in name order.
func ReadSources(sources Sources, registry resource.Registry) ([]api.Manifest, humane.Error) {
	if len(sources.Paths) == 0 {
		return nil, humane.New("No manifests were given.",
			"Pass a file or a directory with `-f <path>`.",
			"Pass `-f -` to read manifests from standard input.")
	}

	manifests := []api.Manifest{}

	for _, path := range sources.Paths {
		decoded, readErr := readSource(path, sources, registry)
		if readErr != nil {
			return nil, readErr
		}

		manifests = append(manifests, decoded...)
	}

	if len(manifests) == 0 {
		return nil, humane.New(fmt.Sprintf("No manifests were found in %s.", sourceNames(sources.Paths)),
			"Check that the files hold documents with apiVersion, kind, metadata and spec.",
			"Pass `--recursive` to include the subdirectories of a directory.",
			"Create manifests from the current configuration with `unifi export`.")
	}

	return manifests, nil
}

// sourceNames lists sources for a message, naming standard input in words.
func sourceNames(paths []string) string {
	names := make([]string, 0, len(paths))

	for _, path := range paths {
		if path == StdinPath {
			path = "standard input"
		}

		names = append(names, path)
	}

	return strings.Join(names, ", ")
}

// readSource decodes one source: standard input, a file or a directory.
func readSource(path string, sources Sources, registry resource.Registry) ([]api.Manifest, humane.Error) {
	if path == StdinPath {
		if sources.Stdin == nil {
			return nil, humane.New("Standard input is not available to read manifests from.",
				"Pass a file with `-f <path>` instead.")
		}

		return Decode(sources.Stdin, "standard input", registry)
	}

	info, statErr := os.Stat(path)
	if statErr != nil {
		return nil, humane.Wrap(statErr, fmt.Sprintf("The manifest source %q cannot be read.", path),
			"Check the path and its permissions.",
			"Pass `-f -` to read manifests from standard input.")
	}

	if !info.IsDir() {
		return readFile(path, registry)
	}

	files, listErr := manifestFiles(path, sources.Recursive)
	if listErr != nil {
		return nil, listErr
	}

	manifests := []api.Manifest{}

	for _, file := range files {
		decoded, readErr := readFile(file, registry)
		if readErr != nil {
			return nil, readErr
		}

		manifests = append(manifests, decoded...)
	}

	return manifests, nil
}

// readFile decodes the manifests of one file.
func readFile(path string, registry resource.Registry) ([]api.Manifest, humane.Error) {
	file, openErr := os.Open(path) //nolint:gosec // G304: the user names the manifest file to read
	if openErr != nil {
		return nil, humane.Wrap(openErr, fmt.Sprintf("The manifest file %q cannot be opened.", path),
			"Check the path and its permissions.")
	}

	defer func() { _ = file.Close() }()

	return Decode(file, path, registry)
}

// manifestFiles lists the manifest files of a directory in name order.
func manifestFiles(directory string, recursive bool) ([]string, humane.Error) {
	files := []string{}

	walkErr := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, entryErr error) error {
		if entryErr != nil {
			return entryErr
		}

		if entry.IsDir() {
			if path != directory && !recursive {
				return fs.SkipDir
			}

			return nil
		}

		if isManifestFile(path) {
			files = append(files, path)
		}

		return nil
	})
	if walkErr != nil {
		return nil, humane.Wrap(walkErr, fmt.Sprintf("The directory %q cannot be read.", directory),
			"Check the path and its permissions.")
	}

	slices.Sort(files)

	return files, nil
}

// isManifestFile reports whether a file name has a manifest extension.
func isManifestFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".yaml", ".yml", ".json":
		return true
	}

	return false
}
