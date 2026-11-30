// Package manifest implements declarative configuration in Kubernetes API
// style: decoding and encoding manifests, exporting a site's configuration,
// and planning and applying the changes that make a site match a set of
// manifests. Applying is idempotent: a manifest that was exported from a site
// plans no changes against that site.
//
//	codec.go   decoding and encoding of manifest documents
//	tree.go    comparison and merging of schema-less spec trees
//	plan.go    planning: which objects to create, update or delete
//	apply.go   executing a plan
//	export.go  dumping a site's configuration as manifests
//	source.go  reading manifests from files, directories and standard input
//	sites.go   grouping manifests by the site they target
//	write.go   writing manifests to a file or a directory tree
package manifest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.yaml.in/yaml/v3"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// Decode reads a stream of YAML documents (or JSON, which is YAML) into
// manifests and validates each against the registry. A document may also be
// a list of manifests, which is what `--output json` prints for several
// objects. source names the stream in error messages.
func Decode(reader io.Reader, source string, registry resource.Registry) ([]api.Manifest, humane.Error) {
	decoder := yaml.NewDecoder(reader)
	manifests := []api.Manifest{}

	for {
		var node yaml.Node

		decodeErr := decoder.Decode(&node)
		if errors.Is(decodeErr, io.EOF) {
			return manifests, nil
		}

		if decodeErr != nil {
			return nil, syntaxError(decodeErr, len(manifests)+1, source)
		}

		for _, item := range manifestNodes(&node) {
			document, itemErr := decodeManifest(item, len(manifests)+1, source, registry)
			if itemErr != nil {
				return nil, itemErr
			}

			if document != nil {
				manifests = append(manifests, *document)
			}
		}
	}
}

// manifestNodes returns the nodes of a document that each hold one manifest:
// the document itself, or the items of a list.
func manifestNodes(node *yaml.Node) []*yaml.Node {
	root := node
	if node.Kind == yaml.DocumentNode && len(node.Content) == 1 {
		root = node.Content[0]
	}

	if root.Kind == yaml.SequenceNode {
		return root.Content
	}

	return []*yaml.Node{root}
}

// decodeManifest decodes and validates one manifest. An empty document, as
// between two separators, yields nil.
func decodeManifest(node *yaml.Node, index int, source string, registry resource.Registry) (*api.Manifest, humane.Error) {
	var document api.Manifest

	if decodeErr := node.Decode(&document); decodeErr != nil {
		return nil, syntaxError(decodeErr, index, source)
	}

	if document.Kind == "" && document.APIVersion == "" && document.Spec == nil {
		return nil, nil
	}

	if validateErr := validate(document, index, source, registry); validateErr != nil {
		return nil, validateErr
	}

	document.Spec = normalizeMap(document.Spec)

	return &document, nil
}

// syntaxError explains a document that cannot be read.
func syntaxError(cause error, index int, source string) humane.Error {
	return humane.Wrap(cause, fmt.Sprintf("Document %d of %s is not valid YAML.", index, source),
		"Fix the syntax at the reported line.",
		"Compare the file with the output of `unifi export`.")
}

// validate checks one decoded document.
func validate(document api.Manifest, index int, source string, registry resource.Registry) humane.Error {
	where := fmt.Sprintf("Document %d of %s", index, source)

	if document.APIVersion != api.APIVersion {
		return humane.New(fmt.Sprintf("%s has the apiVersion %q.", where, document.APIVersion),
			fmt.Sprintf("Set apiVersion to %q.", api.APIVersion))
	}

	if _, known := registry.Lookup(string(document.Kind)); !known {
		return humane.New(fmt.Sprintf("%s has the unknown kind %q.", where, document.Kind),
			fmt.Sprintf("Use one of: %s.", strings.Join(registry.Kinds(), ", ")))
	}

	if strings.TrimSpace(document.Metadata.Name) == "" {
		return humane.New(fmt.Sprintf("%s (%s) has no metadata.name.", where, document.Kind),
			"Set metadata.name to the object's name; apply matches existing objects by it.")
	}

	if document.Spec == nil {
		return humane.New(fmt.Sprintf("%s (%s %q) has no spec.", where, document.Kind, document.Metadata.Name),
			"Add a spec with the object's configuration.")
	}

	return nil
}

// EncodeYAML writes manifests as a stream of YAML documents.
func EncodeYAML(writer io.Writer, manifests []api.Manifest) humane.Error {
	var body bytes.Buffer

	for index, document := range manifests {
		if index > 0 {
			body.WriteString("---\n")
		}

		encoder := yaml.NewEncoder(&body)
		encoder.SetIndent(2)

		if encodeErr := encoder.Encode(document); encodeErr != nil {
			return humane.Wrap(encodeErr, fmt.Sprintf("%s %q could not be encoded.", document.Kind, document.Metadata.Name),
				"Report this as a unifi-cli bug.")
		}

		if closeErr := encoder.Close(); closeErr != nil {
			return humane.Wrap(closeErr, "The manifest stream could not be finished.", "Report this as a unifi-cli bug.")
		}
	}

	if _, writeErr := writer.Write(body.Bytes()); writeErr != nil {
		return humane.Wrap(writeErr, "The manifests could not be written.", "Check that the output is writable.")
	}

	return nil
}
