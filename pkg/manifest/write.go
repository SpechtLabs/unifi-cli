package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	humane "github.com/sierrasoftworks/humane-errors-go"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// Encoding is the file format manifests are written in.
type Encoding string

// The manifest encodings.
const (
	// EncodingYAML writes YAML documents.
	EncodingYAML Encoding = "yaml"

	// EncodingJSON writes JSON.
	EncodingJSON Encoding = "json"
)

// The permissions of written manifests: they may hold pre-shared keys, so
// they are private to the user.
const directoryMode = 0o750

// EncodeJSON writes manifests as one indented JSON array.
func EncodeJSON(writer io.Writer, manifests []api.Manifest) humane.Error {
	if manifests == nil {
		manifests = []api.Manifest{}
	}

	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)

	if encodeErr := encoder.Encode(manifests); encodeErr != nil {
		return humane.Wrap(encodeErr, "The manifests could not be written as JSON.", "Check that the output is writable.")
	}

	return nil
}

// Encode writes manifests in an encoding: a YAML stream, optionally led by a
// comment header, or a JSON array (which cannot carry comments).
func Encode(writer io.Writer, manifests []api.Manifest, encoding Encoding, header string) humane.Error {
	if encoding == EncodingJSON {
		return EncodeJSON(writer, manifests)
	}

	if _, writeErr := io.WriteString(writer, commentBlock(header)); writeErr != nil {
		return humane.Wrap(writeErr, "The manifests could not be written.", "Check that the output is writable.")
	}

	return EncodeYAML(writer, manifests)
}

// commentBlock turns text into YAML comment lines followed by a document
// separator; empty text yields nothing.
func commentBlock(header string) string {
	if strings.TrimSpace(header) == "" {
		return ""
	}

	var block strings.Builder

	for line := range strings.SplitSeq(strings.TrimRight(header, "\n"), "\n") {
		block.WriteString(strings.TrimRight("# "+line, " "))
		block.WriteString("\n")
	}

	block.WriteString("---\n")

	return block.String()
}

// WriteFile writes manifests to one file, creating its directory.
func WriteFile(path string, manifests []api.Manifest, encoding Encoding, header string) humane.Error {
	var body bytes.Buffer

	if encodeErr := Encode(&body, manifests, encoding, header); encodeErr != nil {
		return encodeErr
	}

	return writeBytes(path, body.Bytes())
}

// WriteTree writes one file per manifest below directory, laid out as
// <site>/<kind>/<name>.<encoding>, the kind named like its command, with names turned into slugs. Manifests
// without a site use fallbackSite. It returns the files it wrote, in order.
// Writing the same manifests again produces the same files, so a re-export
// yields a clean diff in version control.
func WriteTree(directory string, manifests []api.Manifest, registry resource.Registry, encoding Encoding, fallbackSite string) ([]string, humane.Error) {
	written := []string{}
	taken := map[string]bool{}

	for _, document := range manifests {
		plural := strings.ToLower(string(document.Kind))
		if descriptor, known := registry.Lookup(string(document.Kind)); known {
			plural = descriptor.Slug()
		}

		site := document.Metadata.Site
		if site == "" {
			site = fallbackSite
		}

		path := freePath(filepath.Join(directory, Slug(site), plural, Slug(document.Metadata.Name)), "."+string(encoding), taken)

		if writeErr := WriteFile(path, []api.Manifest{document}, encoding, ""); writeErr != nil {
			return written, writeErr
		}

		written = append(written, path)
	}

	return written, nil
}

// freePath returns base plus extension, or the first of base-2, base-3, …
// that no earlier object of this export took: names such as "Guest 2" and
// "Guest!" turn into the same slug as a suffixed "Guest", and no object may
// overwrite another's file.
func freePath(base, extension string, taken map[string]bool) string {
	path := base + extension

	for suffix := 2; taken[path]; suffix++ {
		path = fmt.Sprintf("%s-%d%s", base, suffix, extension)
	}

	taken[path] = true

	return path
}

// writeBytes writes a file and the directories above it. The content goes
// to a temporary file that only the user can read and is then renamed over
// the target: an existing file with looser permissions does not keep them,
// and a reader never sees half a file.
func writeBytes(path string, body []byte) humane.Error {
	directory := filepath.Dir(path)

	if mkdirErr := os.MkdirAll(directory, directoryMode); mkdirErr != nil {
		return humane.Wrap(mkdirErr, fmt.Sprintf("The directory for %q could not be created.", path),
			"Check the path and that you may write there.")
	}

	// os.CreateTemp creates the file with mode 0600.
	temporary, createErr := os.CreateTemp(directory, ".unifi-export-*")
	if createErr != nil {
		return humane.Wrap(createErr, fmt.Sprintf("The file %q could not be written.", path),
			"Check the path and that you may write there.")
	}

	_, writeErr := temporary.Write(body)
	closeErr := temporary.Close()

	if renameErr := errors.Join(writeErr, closeErr); renameErr != nil {
		_ = os.Remove(temporary.Name())

		return humane.Wrap(renameErr, fmt.Sprintf("The file %q could not be written.", path),
			"Check that the disk has free space.")
	}

	if renameErr := os.Rename(temporary.Name(), path); renameErr != nil {
		_ = os.Remove(temporary.Name())

		return humane.Wrap(renameErr, fmt.Sprintf("The file %q could not be replaced.", path),
			"Check that the path is a file and that you may write there.")
	}

	return nil
}

// Slug turns a name into a file name: lowercase letters and digits, with
// every run of other characters replaced by one dash. A name without any
// letter or digit becomes "unnamed".
func Slug(name string) string {
	var slug strings.Builder

	pendingDash := false

	for _, char := range strings.ToLower(name) {
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			if pendingDash && slug.Len() > 0 {
				slug.WriteByte('-')
			}

			pendingDash = false

			slug.WriteRune(char)

			continue
		}

		pendingDash = true
	}

	if slug.Len() == 0 {
		return "unnamed"
	}

	return slug.String()
}
