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
	"go.yaml.in/yaml/v4"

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

	for index := 1; ; index++ {
		var node yaml.Node

		decodeErr := decoder.Decode(&node)
		if errors.Is(decodeErr, io.EOF) {
			return manifests, nil
		}

		if decodeErr != nil {
			return nil, syntaxError(decodeErr, index, source)
		}

		for _, item := range manifestNodes(&node) {
			document, itemErr := decodeManifest(item, index, source, registry)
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

	// Only a document with nothing in it, as between two separators, is
	// skipped. One that has some of a manifest is a mistake to report.
	if node.Kind == 0 || node.Tag == "!!null" || (node.Kind == yaml.MappingNode && len(node.Content) == 0) {
		return nil, nil
	}

	if validateErr := validate(document, index, source, registry); validateErr != nil {
		return nil, validateErr
	}

	// The kind is matched ignoring case and stored as the catalog spells
	// it, so that everything after decoding compares kinds exactly.
	if descriptor, known := registry.Lookup(string(document.Kind)); known {
		document.Kind = descriptor.Kind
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

	if kindErr := checkKind(document, where, registry); kindErr != nil {
		return kindErr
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

		// The line width is unlimited so that a long value is never
		// folded: exports stay stable under diff.
		encoder, encoderErr := yaml.NewDumper(&body, yaml.WithV3Defaults(), yaml.WithIndent(2), yaml.WithLineWidth(-1))
		if encoderErr != nil {
			return humane.Wrap(encoderErr, "The manifest stream could not be started.", "Report this as a unifi-cli bug.")
		}

		if encodeErr := encoder.Dump(document); encodeErr != nil {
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

// checkKind accepts only the kind as the catalog spells it, ignoring case.
// A plural or a command name resolves to a kind elsewhere, but in a manifest
// it is a mistake worth pointing out rather than guessing at.
func checkKind(document api.Manifest, where string, registry resource.Registry) humane.Error {
	if document.Kind == "" {
		return humane.New(fmt.Sprintf("%s has no kind.", where),
			fmt.Sprintf("Set kind to one of: %s.", strings.Join(registry.Kinds(), ", ")))
	}

	descriptor, known := registry.Lookup(string(document.Kind))
	if !known {
		return humane.New(fmt.Sprintf("%s has the unknown kind %q.", where, document.Kind),
			fmt.Sprintf("Use one of: %s.", strings.Join(registry.Kinds(), ", ")))
	}

	if !strings.EqualFold(string(descriptor.Kind), string(document.Kind)) {
		return humane.New(fmt.Sprintf("%s has the kind %q, which is not how manifests name a kind.", where, document.Kind),
			fmt.Sprintf("Did you mean `kind: %s`?", descriptor.Kind),
			"List the kinds with `unifi resources get`.")
	}

	return nil
}
