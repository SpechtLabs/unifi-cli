package resourcecmd

import (
	"context"
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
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

	// The slice belongs to the client, which may hand the same listing to
	// the next caller: sort a copy.
	manifests = slices.Clone(manifests)
	sortByName(manifests)

	return manifests, nil
}

// summaries returns the objects of the kind as the list endpoint has them:
// one request, however many objects there are. For kinds of the official
// API a summary carries the name, the identifier and the main fields but
// not the nested configuration, so it serves tables, name lookups and
// existence checks and must never be sent back to the controller.
func (config *config) summaries(ctx context.Context, session app.Session) ([]api.Manifest, humane.Error) {
	manifests, listErr := session.Client.ListResourceSummaries(ctx, session.Site, config.descriptor)
	if listErr != nil {
		return nil, listErr
	}

	manifests = slices.Clone(manifests)
	sortByName(manifests)

	return manifests, nil
}

// sortByName orders objects by name, ignoring case.
func sortByName(manifests []api.Manifest) {
	slices.SortStableFunc(manifests, func(left, right api.Manifest) int {
		return strings.Compare(strings.ToLower(left.Metadata.Name), strings.ToLower(right.Metadata.Name))
	})
}

// selector is how the user referred to one object.
type selector struct {
	// reference is the positional argument: a name or an identifier.
	reference string

	// id is the value of --id, which picks one of several objects that
	// share a name.
	id string

	// keys holds what the key-field flags say, by spec path: the zones of
	// a firewall policy, the type of a DNS record. They pick among objects
	// that share the name.
	keys map[string]string

	// keyed tells that the verb has key-field flags to pick by. `set` has
	// none: there the same flags change the field.
	keyed bool

	// doomed marks a selector of `delete`: an object that is not there is
	// not to be created, so the advice is to list instead.
	doomed bool
}

// selectorOf reads the selector of a command that takes one object.
func selectorOf(cmd *cobra.Command, args []string) selector {
	selected := selector{}
	selected.id, _ = cmd.Flags().GetString(flagID)

	if len(args) > 0 {
		selected.reference = args[0]
	}

	cmd.Flags().VisitAll(func(flag *pflag.Flag) {
		selected.keyed = selected.keyed || len(flag.Annotations[keyPathAnnotation]) == 1
	})

	cmd.Flags().Visit(func(flag *pflag.Flag) {
		if paths := flag.Annotations[keyPathAnnotation]; len(paths) == 1 {
			if selected.keys == nil {
				selected.keys = map[string]string{}
			}

			selected.keys[paths[0]] = flag.Value.String()
		}
	})

	return selected
}

// keyPathAnnotation marks a flag that picks an object by one of its kind's
// key fields, and holds the field's spec path.
const keyPathAnnotation = "unifi_key_path"

// addKeyFlags declares, on a verb that takes one object, a flag per key
// field of the kind that has a typed flag: `--source` and `--destination`
// for firewall policies, `--type` for DNS records. They tell objects with
// the same name apart without an ID.
func (config *config) addKeyFlags(cmd *cobra.Command) {
	for _, flag := range config.flags {
		if !slices.Contains(config.descriptor.KeyFields, flag.Path) {
			continue
		}

		cmd.Flags().String(flag.Name, "", "pick the object by this field, for objects that share a name: "+flag.Usage)
		_ = cmd.Flags().SetAnnotation(flag.Name, keyPathAnnotation, []string{flag.Path})
		_ = cmd.RegisterFlagCompletionFunc(flag.Name, config.flagCompletion(flag))
	}
}

// byKeys keeps the objects whose key fields equal what the key flags say.
// A flag takes what the user sees: the name of a referenced object, or the
// label of an enumeration value.
func (config *config) byKeys(ctx context.Context, session app.Session, matches []api.Manifest, keys map[string]string) []api.Manifest {
	if len(keys) == 0 {
		return matches
	}

	names := config.references(ctx, session, true)

	return slices.DeleteFunc(slices.Clone(matches), func(candidate api.Manifest) bool {
		for path, wanted := range keys {
			value, _ := manifestpkg.Lookup(candidate.Spec, path)
			text := fmt.Sprint(value)

			if !strings.EqualFold(text, wanted) &&
				!strings.EqualFold(config.resolved(path, text, names), wanted) &&
				!strings.EqualFold(text, config.descriptor.Value(wanted)) {
				return true
			}
		}

		return false
	})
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

		if mistake := support.SwitchMistake(cmd, args); mistake != nil {
			return mistake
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

	matches := config.byKeys(ctx, session, matching(manifests, selected.reference), selected.keys)

	switch len(matches) {
	case 0:
		return api.Manifest{}, config.missing(session, manifests, selected)
	case 1:
		return matches[0], nil
	}

	// How to pick comes first: a long list of candidates must not push it
	// out of sight.
	names := config.references(ctx, session, true)
	advice := []string{fmt.Sprintf("Pass `--id <id>` to pick one, for example `--id %s`.", matches[0].Metadata.ID)}

	if keyFlags := config.keyFlagNames(); len(keyFlags) > 0 && selected.keyed {
		advice = append(advice, fmt.Sprintf("Or pick one by what tells them apart: %s.", strings.Join(keyFlags, ", ")))
	}

	for _, match := range matches[:min(len(matches), maxSuggestions)] {
		advice = append(advice, "Candidate: "+config.candidate(match, names)+".")
	}

	if hidden := len(matches) - maxSuggestions; hidden > 0 {
		advice = append(advice, fmt.Sprintf("And %d more; list them all with `%s get --output wide`.", hidden, config.path()))
	}

	return api.Manifest{}, humane.New(
		fmt.Sprintf("%d %s on site %q are named %q.", len(matches), config.descriptor.HumanPlural(), session.Site.Name, selected.reference),
		advice...)
}

// keyFlagNames lists the key-field flags of the kind, as typed.
func (config *config) keyFlagNames() []string {
	names := []string{}

	for _, flag := range config.flags {
		if slices.Contains(config.descriptor.KeyFields, flag.Path) {
			names = append(names, "`--"+flag.Name+"`")
		}
	}

	return names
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
func (config *config) missing(session app.Session, manifests []api.Manifest, selected selector) humane.Error {
	reference := selected.reference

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
	if !config.descriptor.Singleton && !config.descriptor.ReadOnly && !selected.doomed {
		advice = append(advice, fmt.Sprintf("Create it with `%s create %s`.", config.path(), shellQuote(reference)))
	}

	return humane.New(problem, advice...)
}

// fetch returns the full object a selector means, and the summaries it was
// picked from. The name is resolved on the summaries, one request however
// many objects there are, and then the one object is fetched by its ID. For
// kinds of the internal APIs the summary already is the full object.
func (config *config) fetch(ctx context.Context, session app.Session, selected selector) (api.Manifest, []api.Manifest, humane.Error) {
	summaries, listErr := config.summaries(ctx, session)
	if listErr != nil {
		return api.Manifest{}, nil, listErr
	}

	picked, pickErr := config.pick(ctx, session, summaries, selected)
	if pickErr != nil {
		return api.Manifest{}, nil, pickErr
	}

	if config.descriptor.Family != resource.FamilyIntegration {
		return picked, summaries, nil
	}

	full, getErr := session.Client.GetResource(ctx, session.Site, config.descriptor, picked.Metadata.ID)
	if getErr != nil {
		return api.Manifest{}, nil, getErr
	}

	return full, summaries, nil
}

// fetchMutable is fetch for verbs that change the object: it refuses
// objects the system defines.
func (config *config) fetchMutable(ctx context.Context, session app.Session, selected selector) (api.Manifest, []api.Manifest, humane.Error) {
	found, summaries, fetchErr := config.fetch(ctx, session, selected)
	if fetchErr != nil {
		return api.Manifest{}, nil, fetchErr
	}

	if guardErr := config.mutable(found); guardErr != nil {
		return api.Manifest{}, nil, guardErr
	}

	return found, summaries, nil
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
func (config *config) references(ctx context.Context, session app.Session, wide bool) map[api.Kind]map[string]string {
	resolved := map[api.Kind]map[string]string{}

	for _, column := range config.descriptor.Columns {
		// A column that is not shown needs no names: the default table
		// does not pay for the references of the wide one.
		if _, done := resolved[column.Reference]; done || column.Reference == "" || (column.Wide && !wide) {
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

	// Names and identifiers are all a reference needs: a summary has both.
	return session.Client.ListResourceSummaries(ctx, session.Site, descriptor)
}
