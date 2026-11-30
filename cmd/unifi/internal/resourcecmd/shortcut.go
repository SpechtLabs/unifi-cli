package resourcecmd

import (
	"context"
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	planview "github.com/spechtlabs/unifi-cli/pkg/tui/views/plan"
	resourcesview "github.com/spechtlabs/unifi-cli/pkg/tui/views/resources"
)

// ShortcutField is one field a shortcut shows and, when it names a flag,
// lets the user set.
type ShortcutField struct {
	// Object is the name of the object that holds the field.
	Object string

	// Path is the dotted path of the field inside that object's spec.
	Path string

	// Label is the human name of the field.
	Label string

	// Flag is the name of the flag that sets the field on `set`. Empty
	// makes the field display-only.
	Flag string

	// Type is the type of the flag's value. The zero value is String.
	Type FlagType

	// Usage is the flag's help text.
	Usage string

	// Values lists the values an enumerated flag accepts.
	Values []string

	// Enum lists the only values the flag accepts; others are refused.
	Enum []string

	// Range bounds the value of an Int flag.
	Range *Range

	// Reference names the kind the field's identifiers refer to. `get`
	// shows the referenced objects' names.
	Reference api.Kind
}

// Shortcut describes a curated view over selected fields of one or more
// objects of a kind: a subject with `get` and `set` that makes an area of the
// configuration discoverable by name, such as the update settings.
type Shortcut struct {
	// Use is the subject's name.
	Use string

	// Aliases are further names of the subject.
	Aliases []string

	// Short is the one-line help of the subject.
	Short string

	// Long explains the area in UniFi terms.
	Long string

	// Title heads the output of `get`, for example "Automatic updates".
	Title string

	// Noun names the area inside a sentence, for example "automatic
	// updates" or "CyberSecure".
	Noun string

	// Fields are the fields shown and set, in display order.
	Fields []ShortcutField

	// SetExample is the flags of a typical `set`.
	SetExample string
}

// NewShortcut returns the subject of a shortcut: a structural parent with
// `get` and `set` over the shortcut's fields.
func NewShortcut(application *app.App, descriptor resource.Descriptor, shortcut Shortcut) *cobra.Command {
	config := resolve(application, descriptor, nil)

	cmd := support.Structural(&cobra.Command{
		Use:     shortcut.Use,
		Aliases: shortcut.Aliases,
		Short:   shortcut.Short,
		Long:    shortcut.Long,
	})

	cmd.AddCommand(newShortcutGetCommand(config, shortcut), newShortcutSetCommand(config, shortcut))

	return cmd
}

// flag returns the typed flag that sets a shortcut field. References are
// display-only: the flag takes the stored value.
func (field ShortcutField) flag() Flag {
	return Flag{Name: field.Flag, Path: field.Path, Type: field.Type, Usage: field.Usage, Values: field.Values, Enum: field.Enum, Range: field.Range}
}

// named replaces the identifiers of a shortcut's reference fields by the
// names of the objects they refer to. Identifiers that resolve to nothing
// are counted, or kept as they are with wide.
func (config *config) named(ctx context.Context, session app.Session, shortcut Shortcut, fields []resourcesview.Field, wide bool) []resourcesview.Field {
	for index, field := range shortcut.Fields {
		identifiers, isList := fields[index].Value.([]any)
		if field.Reference == "" || !isList {
			continue
		}

		names, namesErr := referenceNames(ctx, session, config.application.Registry(), field.Reference)
		if namesErr != nil {
			continue
		}

		fields[index].Value = namedItems(identifiers, names, wide)
	}

	return fields
}

// namedItems resolves a list of identifiers to names.
func namedItems(identifiers []any, names map[string]string, wide bool) []any {
	resolved := make([]any, 0, len(identifiers))
	unknown := 0

	for _, identifier := range identifiers {
		name, known := names[fmt.Sprint(identifier)]

		switch {
		case known:
			resolved = append(resolved, name)
		case wide:
			resolved = append(resolved, identifier)
		default:
			unknown++
		}
	}

	if unknown > 0 {
		resolved = append(resolved, fmt.Sprintf("+%d unknown", unknown))
	}

	return resolved
}

// shortcutPath returns the command path of a shortcut.
func shortcutPath(config *config, shortcut Shortcut) string {
	return config.path() + " " + shortcut.Use
}

// newShortcutGetCommand returns the `get` of a shortcut.
func newShortcutGetCommand(config *config, shortcut Shortcut) *cobra.Command {
	path := shortcutPath(config, shortcut)

	return &cobra.Command{
		Use:     verbGet,
		Aliases: []string{"list", "ls"},
		Short:   "Show " + shortcut.Noun,
		Long: "Show " + shortcut.Noun + ".\n\n" +
			"`--output wide` adds where each value lives, as `<object>.<field>`.\n" +
			"`--output yaml` and `--output json` print the values by object and field.",
		Example: "  " + path + " get\n  " + path + " get --output wide\n  " + path + " get --output json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scope, scopeErr := support.Begin(cmd, config.application)
			if scopeErr != nil {
				return scopeErr
			}

			defer scope.Working("Reading the settings").Stop()

			session, sessionErr := scope.Session()
			if sessionErr != nil {
				return sessionErr
			}

			objects, loadErr := config.shortcutObjects(scope.Context(), session, shortcut)
			if loadErr != nil {
				return loadErr
			}

			for name, object := range objects {
				objects[name] = shown(object)
			}

			return scope.Emit(shortcutValues(shortcut, objects), func() string {
				fields := config.named(scope.Context(), session, shortcut, shortcutFields(shortcut, objects), scope.Wide())

				return resourcesview.Fields(scope.Theme, shortcut.Title, fields, scope.Width, scope.Wide())
			})
		},
	}
}

// newShortcutSetCommand returns the `set` of a shortcut.
func newShortcutSetCommand(config *config, shortcut Shortcut) *cobra.Command {
	path := shortcutPath(config, shortcut)

	cmd := &cobra.Command{
		Use:   verbSet,
		Short: "Change " + shortcut.Noun,
		Long: "Change " + shortcut.Noun + " and show what changed.\n\n" +
			"Every flag maps to one field; `--dry-run` shows the change without making\n" +
			fmt.Sprintf("it. Fields without a flag can be set with `%s set <%s> --set <field>=<value>`.", config.path(), config.argument),
		Example: "  " + path + " set " + shortcut.SetExample + "\n  " + path + " set " + shortcut.SetExample + " --dry-run",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runShortcutSet(cmd, config, shortcut)
		},
	}

	cmd.Flags().Bool(flagDryRun, false, "show what would change without changing it")

	for _, field := range shortcut.Fields {
		if field.Flag != "" {
			config.addTypedFlag(cmd, field.flag())
		}
	}

	return cmd
}

// runShortcutSet patches the objects behind the flags that were given.
func runShortcutSet(cmd *cobra.Command, config *config, shortcut Shortcut) error {
	given := slices.DeleteFunc(slices.Clone(shortcut.Fields), func(field ShortcutField) bool {
		return field.Flag == "" || !cmd.Flags().Changed(field.Flag)
	})
	if len(given) == 0 {
		return humane.New(fmt.Sprintf("`%s` was given nothing to change.", cmd.CommandPath()),
			fmt.Sprintf("Pass at least one flag; run `%s --help` to list them.", cmd.CommandPath()))
	}

	scope, scopeErr := support.Begin(cmd, config.application)
	if scopeErr != nil {
		return scopeErr
	}

	defer scope.Working("Reading the settings").Stop()

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return sessionErr
	}

	objects, loadErr := config.shortcutObjects(scope.Context(), session, shortcut)
	if loadErr != nil {
		return loadErr
	}

	dryRun, _ := cmd.Flags().GetBool(flagDryRun)
	changes := []manifest.Change{}

	for _, name := range shortcutObjectNames(given) {
		spec, patchErr := config.shortcutSpec(cmd, session, objects[name], given)
		if patchErr != nil {
			return patchErr
		}

		changed, storeErr := config.store(scope.Context(), session, objects[name], spec, dryRun)
		if storeErr != nil {
			return storeErr
		}

		changes = append(changes, manifest.RedactChanges(prefixed(name, changed))...)
	}

	return reportShortcut(scope, shortcut, changes, dryRun)
}

// shortcutSpec returns an object's spec with the given fields that live in
// it set from their flags.
func (config *config) shortcutSpec(cmd *cobra.Command, session app.Session, current api.Manifest, given []ShortcutField) (map[string]any, humane.Error) {
	spec := config.namedSpec(current)

	for _, field := range given {
		if field.Object != current.Metadata.Name {
			continue
		}

		value, valueErr := config.flagValue(cmd.Context(), cmd, session, nil, field.flag())
		if valueErr != nil {
			return nil, valueErr
		}

		if setErr := setPath(spec, field.Path, value); setErr != nil {
			return nil, setErr
		}
	}

	return spec, nil
}

// reportShortcut reports what a shortcut's `set` changed.
func reportShortcut(scope *support.Scope, shortcut Shortcut, changes []manifest.Change, dryRun bool) humane.Error {
	// People read the labels `get` shows.
	changes = shortcut.labeled(changes)

	status, message := support.StatusOK, "Updated "+shortcut.Noun+"."

	switch {
	case len(changes) == 0:
		status, message = support.StatusUnchanged, "Nothing to change: "+shortcut.Noun+" already has these values."
	case dryRun:
		message = "Would update " + shortcut.Noun + " (dry run)."
	}

	result := support.ActionResult{
		Status: status, Action: verbSet,
		Target:  support.ActionTarget{Kind: "settings", Name: shortcut.Noun},
		Changes: changeSentences(changes), Message: message,
	}

	// A dry run that would change something says so in the shared shape:
	// status "ok", marked as a dry run, the changes worded as intentions.
	if dryRun && len(changes) > 0 {
		result.DryRun, result.Changes = true, intentions(changes)
	}

	return scope.Emit(result, func() string {
		switch {
		case len(changes) == 0:
			return notice.Info(scope.Theme, message).Render(scope.Width)
		case dryRun:
			return planview.Pending(scope.Theme, strings.TrimSuffix(message, ".")+":", changes, scope.Width)
		}

		return planview.Applied(scope.Theme, message, changes, scope.Width)
	})
}

// labeled returns changes named by the labels of the shortcut's fields
// instead of their "<object>.<path>".
func (shortcut Shortcut) labeled(changes []manifest.Change) []manifest.Change {
	renamed := make([]manifest.Change, 0, len(changes))

	for _, change := range changes {
		for _, field := range shortcut.Fields {
			if field.Object+"."+field.Path == change.Path {
				change.Path = field.Label
			}
		}

		renamed = append(renamed, change)
	}

	return renamed
}

// store updates an object to spec unless nothing differs or it is a dry run,
// and returns the fields that differ.
func (config *config) store(ctx context.Context, session app.Session, current api.Manifest, spec map[string]any, dryRun bool) ([]manifest.Change, humane.Error) {
	changes := manifest.Compare(config.namedSpec(current), spec)
	if len(changes) == 0 || dryRun {
		return changes, nil
	}

	desired := current
	desired.Spec = spec

	if _, updateErr := session.Client.UpdateResource(ctx, session.Site, config.descriptor, desired); updateErr != nil {
		return nil, updateErr
	}

	return changes, nil
}

// shortcutObjects fetches the objects a shortcut's fields live in, by name.
func (config *config) shortcutObjects(ctx context.Context, session app.Session, shortcut Shortcut) (map[string]api.Manifest, humane.Error) {
	manifests, listErr := config.summaries(ctx, session)
	if listErr != nil {
		return nil, listErr
	}

	objects := map[string]api.Manifest{}

	for _, name := range shortcutObjectNames(shortcut.Fields) {
		found, findErr := config.pick(ctx, session, manifests, selector{reference: name})
		if findErr != nil {
			return nil, humane.Wrap(findErr, fmt.Sprintf("The controller has no %s, which %s needs.", config.label(name), shortcut.Noun),
				"This area may not exist on your UniFi Network version or console model.",
				fmt.Sprintf("List what the controller offers with `%s get`.", config.path()))
		}

		objects[name] = found
	}

	return objects, nil
}

// shortcutObjectNames returns the distinct object names of fields, in order.
func shortcutObjectNames(fields []ShortcutField) []string {
	names := []string{}

	for _, field := range fields {
		if !slices.Contains(names, field.Object) {
			names = append(names, field.Object)
		}
	}

	return names
}

// shortcutFields returns a shortcut's fields with their current values.
func shortcutFields(shortcut Shortcut, objects map[string]api.Manifest) []resourcesview.Field {
	fields := make([]resourcesview.Field, 0, len(shortcut.Fields))

	for _, field := range shortcut.Fields {
		value, _ := lookupPath(objects[field.Object].Spec, field.Path)
		fields = append(fields, resourcesview.Field{Label: field.Label, Value: value, Source: field.Object + "." + field.Path})
	}

	return fields
}

// shortcutValues returns a shortcut's values by object and field path, the
// structured form of `get`.
func shortcutValues(shortcut Shortcut, objects map[string]api.Manifest) map[string]map[string]any {
	values := map[string]map[string]any{}

	for _, field := range shortcut.Fields {
		if values[field.Object] == nil {
			values[field.Object] = map[string]any{}
		}

		value, _ := lookupPath(objects[field.Object].Spec, field.Path)
		values[field.Object][field.Path] = value
	}

	return values
}

// prefixed returns changes with their paths prefixed by the object's name.
func prefixed(name string, changes []manifest.Change) []manifest.Change {
	renamed := make([]manifest.Change, 0, len(changes))

	for _, change := range changes {
		change.Path = name + "." + change.Path
		renamed = append(renamed, change)
	}

	return renamed
}
