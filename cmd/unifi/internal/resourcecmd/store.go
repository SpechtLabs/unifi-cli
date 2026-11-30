package resourcecmd

import (
	"context"
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/internal/app"
	manifestpkg "github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// maxSuggestions caps how many object names an error lists.
const maxSuggestions = 8

// flagID is the flag that picks an object by its identifier.
const flagID = "id"

// list returns the objects of the kind on the session's site, by name.
func (config *config) list(ctx context.Context, session app.Session) ([]api.Manifest, humane.Error) {
	manifests, listErr := session.Client.ListResources(ctx, session.Site, config.descriptor)
	if listErr != nil {
		return nil, listErr
	}

	slices.SortStableFunc(manifests, func(left, right api.Manifest) int {
		return strings.Compare(strings.ToLower(left.Metadata.Name), strings.ToLower(right.Metadata.Name))
	})

	return manifests, nil
}

// selector is how the user referred to one object.
type selector struct {
	// reference is the positional argument: a name or an identifier.
	reference string

	// id is the value of --id, which picks one of several objects that
	// share a name.
	id string
}

// selectorOf reads the selector of a command that takes one object.
func selectorOf(cmd *cobra.Command, args []string) selector {
	selected := selector{}
	selected.id, _ = cmd.Flags().GetString(flagID)

	if len(args) > 0 {
		selected.reference = args[0]
	}

	return selected
}

// addIDFlag declares --id on a verb that takes one object.
func addIDFlag(cmd *cobra.Command) {
	cmd.Flags().String(flagID, "", "pick the object by its `id`, for objects that share a name")
	_ = cmd.RegisterFlagCompletionFunc(flagID, completion.None)
}

// referenceArgs validates that a verb got its one object: by argument, or
// by --id alone.
func (config *config) referenceArgs() cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		id, _ := cmd.Flags().GetString(flagID)
		if len(args) == 1 || (len(args) == 0 && id != "") {
			return nil
		}

		return humane.New(
			fmt.Sprintf("`%s` takes one argument: <%s>.", cmd.CommandPath(), config.argument),
			fmt.Sprintf("Run `%s --help` for examples.", cmd.CommandPath()),
			"Pass `--id <id>` instead to pick an object by its ID.")
	}
}

// pick returns the object a selector means. Several objects can share a
// name; then the selector must carry an ID, and the error lists the
// candidates.
func (config *config) pick(ctx context.Context, session app.Session, manifests []api.Manifest, selected selector) (api.Manifest, humane.Error) {
	if selected.id != "" {
		byID := slices.IndexFunc(manifests, func(manifest api.Manifest) bool { return manifest.Metadata.ID == selected.id })
		if byID >= 0 {
			return manifests[byID], nil
		}

		return api.Manifest{}, humane.New(
			fmt.Sprintf("There is no %s with the ID %q on site %q.", config.descriptor.Singular, selected.id, session.Site.Name),
			fmt.Sprintf("List the IDs with `%s get --output wide`.", config.path()))
	}

	matches := matching(manifests, selected.reference)

	switch len(matches) {
	case 0:
		return api.Manifest{}, config.missing(session, manifests, selected.reference)
	case 1:
		return matches[0], nil
	}

	names := config.references(ctx, session)
	advice := make([]string, 0, len(matches)+1)

	for _, match := range matches[:min(len(matches), maxSuggestions)] {
		advice = append(advice, "Candidate: "+config.candidate(match, names)+".")
	}

	if hidden := len(matches) - maxSuggestions; hidden > 0 {
		advice = append(advice, fmt.Sprintf("And %d more; list them all with `%s get --output wide`.", hidden, config.path()))
	}

	advice = append(advice, fmt.Sprintf("Pass `--id <id>` to pick one, for example `--id %s`.", matches[0].Metadata.ID))

	return api.Manifest{}, humane.New(
		fmt.Sprintf("%d %s on site %q are named %q.", len(matches), config.descriptor.HumanPlural(), session.Site.Name, selected.reference),
		advice...)
}

// candidate describes one of several objects that share a name: the fields
// that tell them apart, with references resolved to names, and the ID.
func (config *config) candidate(manifest api.Manifest, names map[api.Kind]map[string]string) string {
	details := []string{}

	for index, value := range manifestpkg.KeyValues(config.descriptor, manifest.Spec) {
		if value == "" {
			continue
		}

		path := config.descriptor.KeyFields[index]
		details = append(details, path+"="+config.resolved(path, value, names))
	}

	details = append(details, "id="+manifest.Metadata.ID)

	return strings.Join(details, ", ")
}

// resolved returns the name behind a referencing field's value, or the
// value itself.
func (config *config) resolved(path, value string, names map[api.Kind]map[string]string) string {
	for _, column := range config.descriptor.Columns {
		if column.Path != path || column.Reference == "" {
			continue
		}

		if name, known := names[column.Reference][value]; known {
			return name
		}
	}

	return value
}

// matching returns the objects named by a reference, ignoring case, or the
// one object whose identifier it is.
func matching(manifests []api.Manifest, reference string) []api.Manifest {
	wanted := strings.TrimSpace(reference)
	matches := []api.Manifest{}

	for _, manifest := range manifests {
		if strings.EqualFold(strings.TrimSpace(manifest.Metadata.Name), wanted) {
			matches = append(matches, manifest)
		}
	}

	if len(matches) > 0 {
		return matches
	}

	for _, manifest := range manifests {
		if manifest.Metadata.ID != "" && manifest.Metadata.ID == wanted {
			return []api.Manifest{manifest}
		}
	}

	return matches
}

// missing explains that no object is named by a reference.
func (config *config) missing(session app.Session, manifests []api.Manifest, reference string) humane.Error {
	problem := fmt.Sprintf("There is no %s on site %q.", config.label(reference), session.Site.Name)

	if len(manifests) == 0 {
		return humane.New(problem,
			fmt.Sprintf("The site has no %s yet; list them with `%s get`.", config.descriptor.HumanPlural(), config.path()))
	}

	advice := []string{}
	if similar := similarNames(manifests, reference); len(similar) > 0 {
		advice = append(advice, fmt.Sprintf("Did you mean %s?", strings.Join(similar, ", ")))
	}

	advice = append(advice, fmt.Sprintf("List the %s with `%s get`.", config.descriptor.HumanPlural(), config.path()))
	if !config.descriptor.Singleton && !config.descriptor.ReadOnly {
		advice = append(advice, fmt.Sprintf("Create it with `%s create %s`.", config.path(), shellQuote(reference)))
	}

	return humane.New(problem, advice...)
}

// fetch lists the kind's objects and returns the one a selector means.
func (config *config) fetch(ctx context.Context, session app.Session, selected selector) (api.Manifest, humane.Error) {
	manifests, listErr := config.list(ctx, session)
	if listErr != nil {
		return api.Manifest{}, listErr
	}

	return config.pick(ctx, session, manifests, selected)
}

// fetchMutable is fetch for verbs that change the object: it refuses
// objects the system defines.
func (config *config) fetchMutable(ctx context.Context, session app.Session, selected selector) (api.Manifest, humane.Error) {
	found, fetchErr := config.fetch(ctx, session, selected)
	if fetchErr != nil {
		return api.Manifest{}, fetchErr
	}

	if guardErr := config.mutable(found); guardErr != nil {
		return api.Manifest{}, guardErr
	}

	return found, nil
}

// mutable refuses objects the system defines and nobody can change.
func (config *config) mutable(manifest api.Manifest) humane.Error {
	if !manifestpkg.IsSystem(manifest) {
		return nil
	}

	return humane.New(
		fmt.Sprintf("The %s is defined by the system and cannot be changed or deleted.", config.label(manifest.Metadata.Name)),
		fmt.Sprintf("Inspect it with `%s describe --id %s`.", config.path(), manifest.Metadata.ID),
		fmt.Sprintf("Create your own %s next to it with `%s create`.", config.descriptor.Singular, config.path()))
}

// shown returns a manifest as it may be displayed: with its secrets
// redacted.
func shown(manifest api.Manifest) api.Manifest {
	return manifestpkg.RedactManifest(manifest)
}

// indexOf finds an object by name, ignoring case, or by its identifier.
func indexOf(manifests []api.Manifest, reference string) int {
	wanted := strings.TrimSpace(reference)

	return slices.IndexFunc(manifests, func(manifest api.Manifest) bool {
		return strings.EqualFold(strings.TrimSpace(manifest.Metadata.Name), wanted) ||
			(manifest.Metadata.ID != "" && manifest.Metadata.ID == wanted)
	})
}

// similarNames returns the names that contain what the user typed, quoted.
func similarNames(manifests []api.Manifest, reference string) []string {
	needle := strings.ToLower(strings.TrimSpace(reference))
	similar := []string{}

	for _, manifest := range manifests {
		name := strings.ToLower(manifest.Metadata.Name)
		if needle == "" || len(similar) == maxSuggestions {
			break
		}

		if strings.Contains(name, needle) || strings.Contains(needle, name) {
			similar = append(similar, fmt.Sprintf("%q", manifest.Metadata.Name))
		}
	}

	return similar
}

// references resolves the identifiers of the kinds the descriptor's columns
// refer to. A kind that cannot be listed is left out, which makes the views
// show its identifiers as they are: a table must not fail over decoration.
func (config *config) references(ctx context.Context, session app.Session) map[api.Kind]map[string]string {
	resolved := map[api.Kind]map[string]string{}

	for _, column := range config.descriptor.Columns {
		if _, done := resolved[column.Reference]; done || column.Reference == "" {
			continue
		}

		names, namesErr := referenceNames(ctx, session, config.application.Registry(), column.Reference)
		if namesErr != nil {
			config.application.Logger().Warn("references could not be resolved", "kind", string(column.Reference), "error", namesErr.Error())
			continue
		}

		resolved[column.Reference] = names
	}

	return resolved
}

// referenceNames maps the identifiers of a kind's objects to their names.
func referenceNames(ctx context.Context, session app.Session, registry resource.Registry, kind api.Kind) (map[string]string, humane.Error) {
	referenced, listErr := listKind(ctx, session, registry, kind)
	if listErr != nil {
		return nil, listErr
	}

	names := make(map[string]string, len(referenced))
	for _, manifest := range referenced {
		names[manifest.Metadata.ID] = manifest.Metadata.Name
	}

	return names, nil
}

// listKind lists the objects of another kind of the registry.
func listKind(ctx context.Context, session app.Session, registry resource.Registry, kind api.Kind) ([]api.Manifest, humane.Error) {
	descriptor, known := registry.Reference(kind)
	if !known {
		return nil, humane.New(fmt.Sprintf("The kind %q is not registered.", kind),
			"List the kinds with `unifi resources get`.")
	}

	return session.Client.ListResources(ctx, session.Site, descriptor)
}
