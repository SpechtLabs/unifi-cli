package resourcecmd

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
)

// The generic patch flags of `create` and `set`.
const (
	flagSet   = "set"
	flagUnset = "unset"
	flagForce = "force"

	// flagSetStdin sets one field from standard input, so that a secret
	// never has to be typed on the command line.
	flagSetStdin = "set-stdin"
)

// patchConfig holds the generic patch flags.
type patchConfig struct {
	sets      []string
	unsets    []string
	stdinPath string
}

// addPatchFlags declares --set, optionally --unset, and the kind's typed
// flags on a command.
func (config *config) addPatchFlags(cmd *cobra.Command, patch *patchConfig, withUnset bool) {
	flags := cmd.Flags()
	flags.StringArrayVar(&patch.sets, flagSet, nil, "set a field: `path=value`, repeatable; the value is read as YAML, so numbers, booleans and lists like [a,b] work")
	_ = cmd.RegisterFlagCompletionFunc(flagSet, completion.SpecAssignments(config.application, config.descriptor))

	flags.StringVar(&patch.stdinPath, flagSetStdin, "", "set the field at this `path` to what arrives on standard input, for secrets; on a terminal it is asked for, masked")
	_ = cmd.RegisterFlagCompletionFunc(flagSetStdin, completion.SpecPaths(config.application, config.descriptor))

	if withUnset {
		flags.StringArrayVar(&patch.unsets, flagUnset, nil, config.unsetUsage())
		_ = cmd.RegisterFlagCompletionFunc(flagUnset, completion.SpecPaths(config.application, config.descriptor))
	}

	for _, flag := range config.flags {
		config.addTypedFlag(cmd, flag)
	}
}

// unsetUsage is the help of --unset, which is honest about what the kind's
// API does with a field that is taken away.
func (config *config) unsetUsage() string {
	if config.descriptor.Internal() {
		return "clear a field by its `path`, repeatable: the controller's internal API keeps the key and stores an empty value"
	}

	return "remove a field by its `path`, repeatable"
}

// addTypedFlag declares one typed flag and its completion.
func (config *config) addTypedFlag(cmd *cobra.Command, flag Flag) {
	flags := cmd.Flags()
	usage := flag.Usage

	switch {
	case len(flag.Enum) > 0:
		usage += ": " + strings.Join(flag.Enum, ", ")
	case len(flag.Values) > 0:
		usage += ", such as " + strings.Join(flag.Values, ", ")
	case flag.Range != nil:
		usage += flag.Range.hint()
	}

	if flag.Set != nil {
		flag.Type = String
	}

	switch flag.Type {
	case Int:
		flags.Int(flag.Name, 0, usage)
	case Bool:
		flags.Bool(flag.Name, false, usage+fmt.Sprintf("; turn it off with --%s=false", flag.Name))
	case StringList:
		flags.StringSlice(flag.Name, nil, usage+" (comma-separated)")
	case String:
		flags.String(flag.Name, "", usage)
	default:
		flags.String(flag.Name, "", usage)
	}

	_ = cmd.RegisterFlagCompletionFunc(flag.Name, config.flagCompletion(flag))
}

// flagCompletion returns the completion of a typed flag.
func (config *config) flagCompletion(flag Flag) completion.Func {
	switch {
	case flag.Completion != nil:
		return flag.Completion
	case len(flag.Enum) > 0:
		return completion.Fixed(flag.Enum...)
	case len(flag.Values) > 0:
		return completion.Fixed(flag.Values...)
	case flag.Type == Bool:
		return completion.Fixed("true", "false")
	case flag.Reference != "":
		if descriptor, known := config.application.Registry().Reference(flag.Reference); known {
			return completion.ResourcesDescribed(config.application, descriptor, nil)
		}
	}

	return completion.None
}

// patched reports whether the user asked for any change.
func (config *config) patched(cmd *cobra.Command, patch *patchConfig) bool {
	if len(patch.sets) > 0 || len(patch.unsets) > 0 || patch.stdinPath != "" {
		return true
	}

	if slices.ContainsFunc(config.secrets, func(secret SecretInput) bool { return cmd.Flags().Changed(secret.flagName()) }) {
		return true
	}

	return slices.ContainsFunc(config.flags, func(flag Flag) bool { return cmd.Flags().Changed(flag.Name) })
}

// applyPatch applies the typed flags in their declared order, then --set,
// then --unset, to a spec. It mutates spec.
func (config *config) applyPatch(ctx context.Context, cmd *cobra.Command, session app.Session, patch *patchConfig, spec map[string]any) humane.Error {
	// Two flags that refer to the same kind, such as a policy's source and
	// destination zone, share one listing of it.
	lookups := kindCache{}

	for _, flag := range config.flags {
		if !cmd.Flags().Changed(flag.Name) {
			continue
		}

		if flagErr := config.applyFlag(ctx, cmd, session, lookups, flag, spec); flagErr != nil {
			return flagErr
		}
	}

	assignments, parseErr := parseAssignments(patch.sets)
	if parseErr != nil {
		return parseErr
	}

	for _, assignment := range assignments {
		if secretErr := config.refuseSecret(cmd, assignment.path); secretErr != nil {
			return secretErr
		}

		if nested := secretInside(assignment.value, assignment.path); nested != "" {
			return config.secretRefusal(cmd, nested)
		}

		if applyErr := assignment.apply(spec); applyErr != nil {
			return applyErr
		}
	}

	for _, path := range patch.unsets {
		unsetPath(spec, strings.TrimSpace(path))
	}

	return nil
}

// applyFlag sets the path of one typed flag, and what it implies.
func (config *config) applyFlag(ctx context.Context, cmd *cobra.Command, session app.Session, lookups kindCache, flag Flag, spec map[string]any) humane.Error {
	if flag.Set != nil {
		text, _ := cmd.Flags().GetString(flag.Name)

		return flag.Set(spec, text)
	}

	value, valueErr := config.flagValue(ctx, cmd, session, lookups, flag)
	if valueErr != nil {
		return valueErr
	}

	path := flag.Path
	if flag.PathFunc != nil {
		path = flag.PathFunc(spec)
	}

	if setErr := setPath(spec, path, value); setErr != nil {
		return setErr
	}

	for _, implied := range slices.Sorted(maps.Keys(flag.Implies)) {
		if setErr := setPath(spec, implied, flag.Implies[implied]); setErr != nil {
			return setErr
		}
	}

	return nil
}

// flagValue reads a typed flag and resolves references to identifiers.
func (config *config) flagValue(ctx context.Context, cmd *cobra.Command, session app.Session, lookups kindCache, flag Flag) (any, humane.Error) {
	flags := cmd.Flags()

	switch flag.Type {
	case Int:
		number, _ := flags.GetInt(flag.Name)
		return number, checkRange(flag, number)
	case Bool:
		value, _ := flags.GetBool(flag.Name)
		return value, nil
	case StringList:
		items, _ := flags.GetStringSlice(flag.Name)
		return config.resolveList(ctx, session, lookups, flag, items)
	case String:
	}

	text, _ := flags.GetString(flag.Name)
	if flag.Reference != "" {
		return config.resolveReference(ctx, session, lookups, flag, text)
	}

	// The words a table shows for a value are accepted for it, too:
	// "WPA3 Personal" for WPA3_PERSONAL, "tcp/udp" for tcp_udp.
	if len(flag.Enum) > 0 || len(flag.Values) > 0 {
		text = config.descriptor.Value(text)
	}

	allowed, enumErr := checkEnum(flag, text)
	if enumErr != nil {
		return nil, enumErr
	}

	return allowed, nil
}

// checkRange refuses a number outside the flag's range.
func checkRange(flag Flag, number int) humane.Error {
	if flag.Range == nil || (number >= flag.Range.Min && number <= flag.Range.Max) {
		return nil
	}

	return humane.New(fmt.Sprintf("`--%s %d` is out of range.", flag.Name, number),
		fmt.Sprintf("Pass a value from %d to %d.", flag.Range.Min, flag.Range.Max))
}

// checkEnum refuses a value the flag's enumeration does not list and
// returns the listed spelling of one it does.
func checkEnum(flag Flag, text string) (string, humane.Error) {
	if len(flag.Enum) == 0 {
		return text, nil
	}

	for _, allowed := range flag.Enum {
		if strings.EqualFold(allowed, strings.TrimSpace(text)) {
			return allowed, nil
		}
	}

	return "", humane.New(fmt.Sprintf("`--%s` does not accept %q.", flag.Name, text),
		fmt.Sprintf("Use one of: %s.", strings.Join(flag.Enum, ", ")))
}

// resolveList resolves every item of a list flag.
func (config *config) resolveList(ctx context.Context, session app.Session, lookups kindCache, flag Flag, items []string) (any, humane.Error) {
	values := make([]any, 0, len(items))

	for _, item := range items {
		if flag.Reference == "" {
			allowed, enumErr := checkEnum(flag, item)
			if enumErr != nil {
				return nil, enumErr
			}

			values = append(values, allowed)

			continue
		}

		identifier, resolveErr := config.resolveReference(ctx, session, lookups, flag, item)
		if resolveErr != nil {
			return nil, resolveErr
		}

		values = append(values, identifier)
	}

	return values, nil
}

// resolveReference turns the name of a referenced object into its
// identifier.
func (config *config) resolveReference(ctx context.Context, session app.Session, lookups kindCache, flag Flag, name string) (string, humane.Error) {
	referenced, listErr := lookups.list(ctx, session, config.application.Registry(), flag.Reference)
	if listErr != nil {
		return "", humane.Wrap(listErr, fmt.Sprintf("The value of `--%s` could not be resolved.", flag.Name),
			fmt.Sprintf("Set the identifier directly with `--set %s=<id>`.", flag.Path))
	}

	if index := indexOf(referenced, name); index >= 0 {
		return referenced[index].Metadata.ID, nil
	}

	return "", humane.New(fmt.Sprintf("`--%s` names %q, which does not exist.", flag.Name, name),
		fmt.Sprintf("Use one of: %s.", strings.Join(manifestNames(referenced), ", ")))
}

// manifestNames returns the names of manifests.
func manifestNames(manifests []api.Manifest) []string {
	names := make([]string, 0, len(manifests))
	for _, document := range manifests {
		names = append(names, document.Metadata.Name)
	}

	return names
}

// kindCache remembers the listings of referenced kinds for one command, so
// that each kind is asked for once.
type kindCache map[api.Kind][]api.Manifest

// list returns the objects of a kind, from the cache when it was listed
// before.
func (cache kindCache) list(ctx context.Context, session app.Session, registry resource.Registry, kind api.Kind) ([]api.Manifest, humane.Error) {
	if listed, cached := cache[kind]; cached {
		return listed, nil
	}

	listed, listErr := listKind(ctx, session, registry, kind)
	if listErr != nil {
		return nil, listErr
	}

	if cache != nil {
		cache[kind] = listed
	}

	return listed, nil
}

// addForceFlag declares --force on a verb that writes a spec.
func addForceFlag(cmd *cobra.Command) {
	cmd.Flags().Bool(flagForce, false, "send fields that no object of the kind on this site has, instead of refusing them as typos")
}

// checkFields refuses a spec with top-level fields the kind is not known to
// have, unless --force is given, and notes unknown nested fields on the
// diagnostics stream. reference holds the objects of the kind to learn the
// fields from; the kind's typed flags and create defaults count as known.
func (config *config) checkFields(scope *support.Scope, label string, spec map[string]any, reference []api.Manifest) humane.Error {
	extra := slices.Collect(maps.Keys(config.defaults))

	for _, flag := range config.flags {
		extra = append(extra, flag.Path)
		extra = append(extra, slices.Collect(maps.Keys(flag.Implies))...)
	}

	check := manifest.CheckFields(spec, manifest.KnownFields(config.descriptor, reference, extra))

	if force, _ := scope.Cmd.Flags().GetBool(flagForce); !force {
		if fieldErr := check.Error(label, "--"+flagForce); fieldErr != nil {
			return fieldErr
		}
	}

	for _, warning := range check.Warnings(label) {
		scope.Note(notice.Warning(scope.Theme, warning,
			fmt.Sprintf("Check the spelling against `%s get <%s> --output yaml`.", config.path(), config.argument)).Render(scope.Width))
	}

	return nil
}

// refuseSecret refuses a `--set` of a secret field. A command line is
// visible to every user of the machine and kept in the shell's history; a
// secret comes from standard input, an editor or a manifest instead.
func (config *config) refuseSecret(cmd *cobra.Command, path string) humane.Error {
	segments := strings.Split(path, ".")
	key, parent := segments[len(segments)-1], ""

	if len(segments) > 1 {
		parent = segments[len(segments)-2]
	}

	if !manifest.IsSecretKey(key, parent) {
		return nil
	}

	return config.secretRefusal(cmd, path)
}

// secretInside returns the path of the first secret a parsed `--set` value
// carries inside it, such as the shared secret of a server in a list, or ""
// when it carries none. An empty value and the redaction placeholder give
// nothing away and are let through.
func secretInside(value any, path string) string {
	switch typed := value.(type) {
	case map[string]any:
		return secretInObject(typed, path)
	case []any:
		for index, item := range typed {
			if nested := secretInside(item, fmt.Sprintf("%s[%d]", path, index)); nested != "" {
				return nested
			}
		}
	}

	return ""
}

// secretInObject is secretInside for an object: one of its own fields, or
// something further down.
func secretInObject(object map[string]any, path string) string {
	// The object's own key is the parent of its fields.
	_, own := lastSegments(path)

	for _, key := range slices.Sorted(maps.Keys(object)) {
		child := path + "." + key

		text, isText := object[key].(string)
		if manifest.IsSecretKey(key, own) && isText && text != "" && text != manifest.Redacted {
			return child
		}

		if nested := secretInside(object[key], child); nested != "" {
			return nested
		}
	}

	return ""
}

// lastSegments returns the last key of a dotted path, without a list index,
// and the key before it.
func lastSegments(path string) (parent, key string) {
	segments := strings.Split(path, ".")
	for index, segment := range segments {
		segments[index], _, _ = strings.Cut(segment, "[")
	}

	key = segments[len(segments)-1]
	if len(segments) > 1 {
		parent = segments[len(segments)-2]
	}

	return parent, key
}

// secretRefusal explains that a secret is not taken from the command line,
// and how it is supplied instead.
func (config *config) secretRefusal(cmd *cobra.Command, path string) humane.Error {
	advice := []string{"Command lines are visible to other users of the machine and are kept in shell history."}

	for _, secret := range config.secrets {
		if secret.Path == path {
			advice = append(advice, fmt.Sprintf("Pipe it in and pass `--%s`.", secret.flagName()))
		}
	}

	// A field inside a list has no path `--set-stdin` could address.
	if !indexed(path) {
		advice = append(advice, fmt.Sprintf("Pipe it in and pass `--%s %s`; on a terminal that flag asks for it, masked.", flagSetStdin, path))
	}

	advice = append(advice, fmt.Sprintf("Or set it in your editor with `%s edit`, or in a manifest with `unifi apply`.", config.path()))

	return humane.New(fmt.Sprintf("`%s` does not take the secret %q from the command line.", cmd.CommandPath(), path), advice...)
}

// indexed reports whether a dotted path goes through an item of a list:
// one of its segments is a number or carries an index in brackets. Fields
// are only addressed by name; an item of a list is reached by replacing the
// list, in an editor or a manifest.
func indexed(path string) bool {
	for segment := range strings.SplitSeq(path, ".") {
		if _, numberErr := strconv.Atoi(segment); numberErr == nil || strings.Contains(segment, "[") {
			return true
		}
	}

	return false
}

// throughList reports whether a dotted path leads through a list of a
// spec, indexed or not: `auth_servers.x_secret` does when auth_servers is a
// list.
func throughList(spec map[string]any, path string) bool {
	if indexed(path) {
		return true
	}

	segments := strings.Split(path, ".")
	for end := 1; end < len(segments); end++ {
		if value, _ := manifest.Lookup(spec, strings.Join(segments[:end], ".")); value != nil {
			if _, isList := value.([]any); isList {
				return true
			}
		}
	}

	return false
}
