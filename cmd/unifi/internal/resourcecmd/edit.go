package resourcecmd

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// editHeader is the comment at the top of the file the editor opens.
const editHeader = "Edit the object below, then save and close the editor to apply it.\n" +
	"Lines starting with '#' are ignored. To cancel, close without saving\n" +
	"or delete everything."

// draftPrefix starts the name of the temporary file the editor opens. It
// uses underscores because terminals and notices wrap at hyphens, which would
// break the path in two when it is printed.
const draftPrefix = "unifi_edit_"

// newEditCommand returns `edit <name>`.
func newEditCommand(config *config) *cobra.Command {
	descriptor := config.descriptor

	cmd := &cobra.Command{
		Use:   fmt.Sprintf("edit <%s>", config.argument),
		Short: fmt.Sprintf("Edit %s in your editor", resource.Indefinite(descriptor.Singular)),
		Long: fmt.Sprintf("Open %s as a YAML manifest in your editor and apply it on save.\n\n", resource.Indefinite(descriptor.Singular)) +
			"The editor is taken from $VISUAL, then $EDITOR, then `vi`. What you save\n" +
			"becomes the object's new state: removing a field removes it. Closing\n" +
			"without changes, or emptying the file, cancels the edit.\n\n" +
			"Secrets such as passphrases and keys are shown as `<redacted>`. Leave that\n" +
			"as it is to keep a secret, or type a new value over it to change it.\n\n" +
			"When the result is not a valid manifest or the controller rejects it,\n" +
			"your edits are kept in a file whose path is printed, so nothing is lost.",
		Example: config.example(
			"edit "+config.quotedName(),
			"edit "+config.quotedName()+"   # with EDITOR=\"code --wait\"",
		),
		Args:              config.referenceArgs(),
		ValidArgsFunction: completion.FirstArg(completion.ResourcesDescribed(config.application, descriptor, config.descriptions)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runEdit(cmd, config, selectorOf(cmd, args))
		},
	}

	addIDFlag(cmd)
	config.addKeyFlags(cmd)
	addForceFlag(cmd)
	support.AddYesFlag(cmd)

	return cmd
}

// runEdit round-trips an object through the user's editor.
func runEdit(cmd *cobra.Command, config *config, selected selector) error {
	scope, scopeErr := support.Begin(cmd, config.application)
	if scopeErr != nil {
		return scopeErr
	}

	defer scope.Working("Looking up the " + config.descriptor.Singular).Stop()

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return sessionErr
	}

	current, summaries, fetchErr := config.fetchMutable(scope.Context(), session, selected)
	if fetchErr != nil {
		return fetchErr
	}

	original, encodeErr := config.editable(current)
	if encodeErr != nil {
		return encodeErr
	}

	path, writeErr := writeDraft(config, original)
	if writeErr != nil {
		return writeErr
	}

	// The editor takes over the terminal.
	scope.StopProgress()

	if editorErr := config.editor(cmd, path); editorErr != nil {
		_ = os.Remove(path)

		return editorErr
	}

	edited, readErr := os.ReadFile(path) //nolint:gosec // G304: the draft this command created itself
	if readErr != nil {
		return humane.Wrap(readErr, fmt.Sprintf("The edited file %q could not be read back.", path),
			"Run the command again.")
	}

	if reason := canceled(original, edited); reason != "" {
		_ = os.Remove(path)

		return scope.Acted(config.acted(support.StatusUnchanged, verbEdit, current, nil, "Edit canceled: "+reason))
	}

	spec, parseErr := config.parseDraft(edited, current)
	if parseErr != nil {
		return keepDraft(parseErr, fmt.Sprintf("The edited %s is not a valid manifest.", config.descriptor.Singular), path)
	}

	added := map[string]any{}
	for _, change := range manifest.Compare(config.namedSpec(current), spec) {
		if change.Old == nil && change.New != nil {
			_ = manifest.Set(added, change.Path, change.New)
		}
	}

	if fieldErr := config.checkFields(scope, "edited "+config.descriptor.Singular, added, append(summaries, current)); fieldErr != nil {
		return keepDraft(fieldErr, fmt.Sprintf("The edited %s has a field that looks like a typo.", config.descriptor.Singular), path)
	}

	if reviseErr := config.revise(scope, session, current, spec, revision{
		action:    verbEdit,
		unchanged: "Edit canceled: the saved manifest equals the current object.",
	}); reviseErr != nil {
		return keepDraft(reviseErr, fmt.Sprintf("The edited %s could not be applied.", config.label(current.Metadata.Name)), path)
	}

	_ = os.Remove(path)

	return nil
}

// editable renders an object the way the editor shows it: a manifest without
// the identifier and without the name repeated in the spec.
func (config *config) editable(current api.Manifest) ([]byte, humane.Error) {
	document := current
	document.Metadata.ID = ""
	document.Status = nil

	// The draft sits in a temporary file and on the screen: no secrets.
	spec := manifest.Redact(config.namedSpec(current))
	delete(spec, config.descriptor.NameField)
	document.Spec = spec

	var body bytes.Buffer

	header := editHeader + "\n\n" + fmt.Sprintf("%s %q on site %q", config.title(), current.Metadata.Name, current.Metadata.Site)
	if encodeErr := manifest.Encode(&body, []api.Manifest{document}, manifest.EncodingYAML, header); encodeErr != nil {
		return nil, encodeErr
	}

	return body.Bytes(), nil
}

// writeDraft stores the editable manifest in a temporary file.
func writeDraft(config *config, content []byte) (string, humane.Error) {
	draft, createErr := os.CreateTemp("", draftPrefix+manifest.Slug(string(config.descriptor.Kind))+"_*.yaml")
	if createErr != nil {
		return "", humane.Wrap(createErr, "A temporary file for the editor could not be created.",
			"Check that the temporary directory ($TMPDIR) is writable.")
	}

	defer func() { _ = draft.Close() }()

	if _, writeErr := draft.Write(content); writeErr != nil {
		_ = os.Remove(draft.Name())

		return "", humane.Wrap(writeErr, "The temporary file for the editor could not be written.",
			"Check that the temporary directory ($TMPDIR) has free space.")
	}

	return draft.Name(), nil
}

// canceled returns why an edit counts as canceled, or "" when it does not.
func canceled(original, edited []byte) string {
	if bytes.Equal(original, edited) {
		return "the file was not changed."
	}

	for line := range strings.SplitSeq(string(edited), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && trimmed != "---" && !strings.HasPrefix(trimmed, "#") {
			return ""
		}
	}

	return "the file was emptied."
}

// parseDraft decodes the edited manifest into the object's new spec.
func (config *config) parseDraft(edited []byte, current api.Manifest) (map[string]any, humane.Error) {
	documents, decodeErr := manifest.Decode(bytes.NewReader(edited), "the edited file", config.application.Registry())
	if decodeErr != nil {
		return nil, decodeErr
	}

	if len(documents) != 1 {
		return nil, humane.New(fmt.Sprintf("The edited file holds %d manifests instead of one.", len(documents)),
			"Keep exactly one document in the file.")
	}

	document := documents[0]
	if !strings.EqualFold(string(document.Kind), string(config.descriptor.Kind)) {
		return nil, humane.New(fmt.Sprintf("The kind was changed from %s to %s.", config.descriptor.Kind, document.Kind),
			"Leave apiVersion and kind as they are; only metadata.name and the spec can be edited.")
	}

	if config.descriptor.Singleton && !strings.EqualFold(document.Metadata.Name, current.Metadata.Name) {
		return nil, humane.New(fmt.Sprintf("%s cannot be renamed.", sentenceStart(resource.Indefinite(config.descriptor.Singular))),
			fmt.Sprintf("Leave metadata.name as %q.", current.Metadata.Name))
	}

	// Secrets the user left redacted keep the value the controller has.
	spec, secretErr := manifest.Unredact(manifest.Normalize(document.Spec), config.namedSpec(current), "edited "+config.descriptor.Singular)
	if secretErr != nil {
		return nil, secretErr
	}

	if config.descriptor.NameField != "" {
		spec[config.descriptor.NameField] = document.Metadata.Name
	}

	return spec, nil
}

// keepDraft wraps a failed edit with where the user's work was kept.
func keepDraft(cause humane.Error, problem, path string) humane.Error {
	return humane.Wrap(cause, problem,
		fmt.Sprintf("Your edits are kept in %s.", path),
		"Fix that file and apply it with `unifi apply -f <file>`.")
}
