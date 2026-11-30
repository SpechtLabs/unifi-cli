package resourcecmd

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v4"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// createConfig holds the flags of `create`.
type createConfig struct {
	patch patchConfig
	file  string
}

// newCreateCommand returns `create <name>`.
func newCreateCommand(config *config) *cobra.Command {
	cfg := &createConfig{}
	descriptor := config.descriptor

	cmd := &cobra.Command{
		Use:   fmt.Sprintf("create <%s>", config.argument),
		Short: fmt.Sprintf("Create %s", resource.Indefinite(descriptor.Singular)),
		Long: fmt.Sprintf("Create %s from flags, from a file, or from both.\n\n", resource.Indefinite(descriptor.Singular)) +
			"`--set path=value` sets any field; address nested fields with dots. Values\n" +
			"are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list.\n" +
			"`-f` reads a manifest or a bare spec (`-f -` reads standard input); flags\n" +
			"are applied on top of it. With a manifest that carries metadata.name, the\n" +
			"name argument can be left out.\n\n" +
			fmt.Sprintf("The quickest way to a valid spec is an existing object:\n`%s get <%s> --output yaml`.", config.path(), config.argument),
		Example: config.example(
			strings.TrimSpace("create "+config.quotedName()+" "+config.examples.Create),
			"create "+config.quotedName()+" --filename "+descriptor.Plural+".yaml",
			"create "+config.quotedName()+" -f - < spec.yaml",
		),
		Args: support.RangeArgs(0, config.argument),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCreate(cmd, config, cfg, args)
		},
	}

	cmd.Flags().StringVarP(&cfg.file, "filename", "f", "", "read the object from a manifest or spec `file`; - reads standard input")
	_ = cmd.MarkFlagFilename("filename", "yaml", "yml", "json")

	// --file was the flag's name before it was aligned with apply and diff.
	cmd.Flags().StringVar(&cfg.file, "file", "", "read the object from a manifest or spec `file`")
	_ = cmd.Flags().MarkDeprecated("file", "use --filename (-f) instead")

	addForceFlag(cmd)
	support.AddYesFlag(cmd)
	config.addSecretFlags(cmd)

	config.addPatchFlags(cmd, &cfg.patch, false)

	return cmd
}

// runCreate builds the object and creates it.
func runCreate(cmd *cobra.Command, config *config, cfg *createConfig, args []string) error {
	scope, scopeErr := support.Begin(cmd, config.application)
	if scopeErr != nil {
		return scopeErr
	}

	name, fileSpec, readErr := config.readObject(cmd, cfg.file)
	if readErr != nil {
		return readErr
	}

	// Defaults first, the file over them, flags over both.
	spec, defaultsErr := config.withDefaults(fileSpec)
	if defaultsErr != nil {
		return defaultsErr
	}

	if len(args) == 1 {
		name = args[0]
	}

	if strings.TrimSpace(name) == "" {
		return humane.New(fmt.Sprintf("The new %s has no %s.", config.descriptor.Singular, config.argument),
			fmt.Sprintf("Pass it as the argument: `%s create <%s>`.", config.path(), config.argument))
	}

	defer scope.Working("Creating the " + config.descriptor.Singular).Stop()

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return sessionErr
	}

	if patchErr := config.applyPatch(scope.Context(), cmd, session, &cfg.patch, spec); patchErr != nil {
		return patchErr
	}

	// --set-stdin goes first: what it supplies may be the very secret the
	// kind requires.
	if stdinErr := config.applySetStdin(scope, &cfg.patch, spec, cfg.file == manifest.StdinPath); stdinErr != nil {
		return stdinErr
	}

	if secretErr := config.applySecrets(scope, nil, spec, cfg.file == manifest.StdinPath); secretErr != nil {
		return secretErr
	}

	desired, checkErr := config.checkedNew(scope, session, name, spec)
	if checkErr != nil {
		return checkErr
	}

	created, createErr := session.Client.CreateResource(scope.Context(), session.Site, config.descriptor, desired)
	if createErr != nil {
		return createErr
	}

	message := fmt.Sprintf("Created the %s.", config.label(name))

	return scope.Acted(config.acted(support.StatusOK, verbCreate, created, nil, message),
		fmt.Sprintf("Inspect it with `%s describe %s`.", config.path(), shellQuote(name)))
}

// reference returns the objects a new one is compared with: the summaries of
// the kind and, for a kind whose summaries leave fields out, one object in
// full. That one request is what makes the field and type checks worth
// having; when it fails, the summaries alone have to do.
func (config *config) reference(ctx context.Context, session app.Session, summaries []api.Manifest) []api.Manifest {
	if len(summaries) == 0 || config.descriptor.Family != resource.FamilyIntegration {
		return summaries
	}

	full, getErr := session.Client.GetResource(ctx, session.Site, config.descriptor, summaries[0].Metadata.ID)
	if getErr != nil {
		return summaries
	}

	return append(slices.Clone(summaries), full)
}

// withDefaults returns the kind's create defaults overlaid with a spec.
func (config *config) withDefaults(spec map[string]any) (map[string]any, humane.Error) {
	merged := map[string]any{}

	for _, path := range slices.Sorted(maps.Keys(config.defaults)) {
		if setErr := setPath(merged, path, config.defaults[path]); setErr != nil {
			return nil, setErr
		}
	}

	overlay(merged, manifest.Normalize(spec))

	return manifest.Normalize(merged), nil
}

// overlay copies the fields of source over target, merging nested objects.
func overlay(target, source map[string]any) {
	for key, value := range source {
		sourceObject, sourceIsObject := value.(map[string]any)
		targetObject, targetIsObject := target[key].(map[string]any)

		if sourceIsObject && targetIsObject {
			overlay(targetObject, sourceObject)
			continue
		}

		target[key] = value
	}
}

// checkedNew returns the manifest of a new object after every check that can
// be made before asking the controller: its secrets are real, no object has
// its identity, and its fields are the kind's, with the kind's types.
func (config *config) checkedNew(scope *support.Scope, session app.Session, name string, spec map[string]any) (api.Manifest, humane.Error) {
	existing, listErr := config.summaries(scope.Context(), session)
	if listErr != nil {
		return api.Manifest{}, listErr
	}

	delete(spec, config.descriptor.NameField)

	label := "new " + config.label(name)

	// A manifest printed without --show-secrets cannot create an object:
	// there is no existing secret to keep.
	spec, secretErr := manifest.Unredact(spec, nil, label)
	if secretErr != nil {
		return api.Manifest{}, secretErr
	}

	desired := api.Manifest{
		APIVersion: api.APIVersion,
		Kind:       config.descriptor.Kind,
		Metadata:   api.Metadata{Name: name, Site: session.Site.Name},
		Spec:       spec,
	}

	if existsErr := config.unused(desired, existing, session.Site.Name); existsErr != nil {
		return api.Manifest{}, existsErr
	}

	// Without a schema, an object the controller already has is the best
	// reference for what the fields of this kind are and hold.
	reference := config.reference(scope.Context(), session, existing)

	if fieldErr := config.checkFields(scope, label, spec, reference); fieldErr != nil {
		return api.Manifest{}, fieldErr
	}

	if len(reference) > 0 {
		if typeErr := manifest.CheckTypes(spec, reference[len(reference)-1].Spec, label); typeErr != nil {
			return api.Manifest{}, typeErr
		}
	}

	return desired, nil
}

// unused checks that no object with the identity of the new one exists.
// Kinds whose objects are told apart by more than their name, such as DNS
// records of different types, may repeat a name; ephemeral kinds, such as
// vouchers, may repeat anything.
func (config *config) unused(desired api.Manifest, existing []api.Manifest, site string) humane.Error {
	if config.descriptor.Ephemeral {
		return nil
	}

	identity := manifest.Identity(config.descriptor, desired)
	name := desired.Metadata.Name

	for _, other := range existing {
		if manifest.Identity(config.descriptor, other) != identity {
			continue
		}

		return humane.New(fmt.Sprintf("The %s already exists on site %q.", config.label(name), site),
			fmt.Sprintf("Change it with `%s set %s --set <path>=<value>`.", config.path(), shellQuote(name)),
			"Pick another name to create a second one.")
	}

	return nil
}

// readObject reads the name and the spec of an object from a file holding
// either a manifest or a bare spec. Without a file both are empty.
func (config *config) readObject(cmd *cobra.Command, path string) (string, map[string]any, humane.Error) {
	if path == "" {
		return "", map[string]any{}, nil
	}

	content, source, readErr := readInput(cmd, path)
	if readErr != nil {
		return "", nil, readErr
	}

	var tree map[string]any
	if decodeErr := yaml.Unmarshal(content, &tree); decodeErr != nil {
		return "", nil, humane.Wrap(decodeErr, fmt.Sprintf("%s is not valid YAML.", source),
			"Fix the syntax at the reported line.",
			fmt.Sprintf("Compare it with `%s get <%s> --output yaml`.", config.path(), config.argument))
	}

	_, hasKind := tree["kind"]
	_, hasVersion := tree["apiVersion"]

	if !hasKind && !hasVersion {
		return "", manifest.Normalize(tree), nil
	}

	return config.readManifest(content, source)
}

// readManifest decodes a file that holds exactly one manifest of the kind.
func (config *config) readManifest(content []byte, source string) (string, map[string]any, humane.Error) {
	documents, decodeErr := manifest.Decode(bytes.NewReader(content), source, config.application.Registry())
	if decodeErr != nil {
		return "", nil, decodeErr
	}

	if len(documents) != 1 {
		return "", nil, humane.New(fmt.Sprintf("%s holds %d manifests; `create` takes exactly one.", source, len(documents)),
			"Create several objects at once with `unifi apply -f <file>`.")
	}

	document := documents[0]
	if !strings.EqualFold(string(document.Kind), string(config.descriptor.Kind)) {
		return "", nil, humane.New(
			fmt.Sprintf("%s holds %s, but `%s create` creates %s.", source,
				resource.Indefinite(string(document.Kind)), config.path(), resource.Indefinite(string(config.descriptor.Kind))),
			"Apply manifests of any kind with `unifi apply -f <file>`.")
	}

	spec := document.Spec
	if spec == nil {
		spec = map[string]any{}
	}

	return document.Metadata.Name, spec, nil
}

// readInput reads a file, or standard input for "-". It returns the content
// and how to name the source in messages.
func readInput(cmd *cobra.Command, path string) ([]byte, string, humane.Error) {
	if path == manifest.StdinPath {
		content, readErr := io.ReadAll(cmd.InOrStdin())
		if readErr != nil {
			return nil, "", humane.Wrap(readErr, "Standard input could not be read.", "Pass a file with `-f <path>` instead.")
		}

		return content, "Standard input", nil
	}

	content, readErr := os.ReadFile(path) //nolint:gosec // G304: the user names the file to read
	if readErr != nil {
		return nil, "", humane.Wrap(readErr, fmt.Sprintf("The file %q cannot be read.", path),
			"Check the path and its permissions.")
	}

	return content, fmt.Sprintf("The file %q", path), nil
}
