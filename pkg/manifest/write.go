package manifest

import (
	"bytes"
	"encoding/json"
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
const (
	directoryMode = 0o750
	fileMode      = 0o600
)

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
// <site>/<plural>/<name>.<encoding> with names turned into slugs. Manifests
// without a site use fallbackSite. It returns the files it wrote, in order.
// Writing the same manifests again produces the same files, so a re-export
// yields a clean diff in version control.
func WriteTree(directory string, manifests []api.Manifest, registry resource.Registry, encoding Encoding, fallbackSite string) ([]string, humane.Error) {
	written := []string{}
	taken := map[string]int{}

	for _, document := range manifests {
		plural := strings.ToLower(string(document.Kind))
		if descriptor, known := registry.Lookup(string(document.Kind)); known {
			plural = descriptor.Plural
		}

		site := document.Metadata.Site
		if site == "" {
			site = fallbackSite
		}

		base := filepath.Join(directory, Slug(site), plural, Slug(document.Metadata.Name))

		taken[base]++
		if taken[base] > 1 {
			base = fmt.Sprintf("%s-%d", base, taken[base])
		}

		path := base + "." + string(encoding)

		if writeErr := WriteFile(path, []api.Manifest{document}, encoding, ""); writeErr != nil {
			return written, writeErr
		}

		written = append(written, path)
	}

	return written, nil
}

// writeBytes writes a file and the directories above it.
func writeBytes(path string, body []byte) humane.Error {
	if mkdirErr := os.MkdirAll(filepath.Dir(path), directoryMode); mkdirErr != nil {
		return humane.Wrap(mkdirErr, fmt.Sprintf("The directory for %q could not be created.", path),
			"Check the path and that you may write there.")
	}

	if writeErr := os.WriteFile(path, body, fileMode); writeErr != nil {
		return humane.Wrap(writeErr, fmt.Sprintf("The file %q could not be written.", path),
			"Check the path and that you may write there.")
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
