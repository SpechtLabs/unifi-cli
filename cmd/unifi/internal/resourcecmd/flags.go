package resourcecmd

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// The generic patch flags of `create` and `set`.
const (
	flagSet   = "set"
	flagUnset = "unset"
)

// patchConfig holds the generic patch flags.
type patchConfig struct {
	sets   []string
	unsets []string
}

// addPatchFlags declares --set, optionally --unset, and the kind's typed
// flags on a command.
func (config *config) addPatchFlags(cmd *cobra.Command, patch *patchConfig, withUnset bool) {
	flags := cmd.Flags()
	flags.StringArrayVar(&patch.sets, flagSet, nil, "set a field: `path=value`, repeatable; the value is read as YAML, so numbers, booleans and lists like [a,b] work")
	_ = cmd.RegisterFlagCompletionFunc(flagSet, completion.SpecAssignments(config.application, config.descriptor))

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
		flags.Bool(flag.Name, false, usage)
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
			return completion.Resources(config.application, descriptor)
		}
	}

	return completion.None
}

// patched reports whether the user asked for any change.
func (config *config) patched(cmd *cobra.Command, patch *patchConfig) bool {
	if len(patch.sets) > 0 || len(patch.unsets) > 0 {
		return true
	}

	return slices.ContainsFunc(config.flags, func(flag Flag) bool { return cmd.Flags().Changed(flag.Name) })
}

// applyPatch applies the typed flags in their declared order, then --set,
// then --unset, to a spec. It mutates spec.
func (config *config) applyPatch(ctx context.Context, cmd *cobra.Command, session app.Session, patch *patchConfig, spec map[string]any) humane.Error {
	for _, flag := range config.flags {
		if !cmd.Flags().Changed(flag.Name) {
			continue
		}

		if flagErr := config.applyFlag(ctx, cmd, session, flag, spec); flagErr != nil {
			return flagErr
		}
	}

	assignments, parseErr := parseAssignments(patch.sets)
	if parseErr != nil {
		return parseErr
	}

	for _, assignment := range assignments {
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
func (config *config) applyFlag(ctx context.Context, cmd *cobra.Command, session app.Session, flag Flag, spec map[string]any) humane.Error {
	if flag.Set != nil {
		text, _ := cmd.Flags().GetString(flag.Name)

		return flag.Set(spec, text)
	}

	value, valueErr := config.flagValue(ctx, cmd, session, flag)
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
func (config *config) flagValue(ctx context.Context, cmd *cobra.Command, session app.Session, flag Flag) (any, humane.Error) {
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
		return config.resolveList(ctx, session, flag, items)
	case String:
	}

	text, _ := flags.GetString(flag.Name)
	if flag.Reference != "" {
		return config.resolveReference(ctx, session, flag, text)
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
func (config *config) resolveList(ctx context.Context, session app.Session, flag Flag, items []string) (any, humane.Error) {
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

		identifier, resolveErr := config.resolveReference(ctx, session, flag, item)
		if resolveErr != nil {
			return nil, resolveErr
		}

		values = append(values, identifier)
	}

	return values, nil
}

// resolveReference turns the name of a referenced object into its
// identifier.
func (config *config) resolveReference(ctx context.Context, session app.Session, flag Flag, name string) (string, humane.Error) {
	referenced, listErr := listKind(ctx, session, config.application.Registry(), flag.Reference)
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
	for _, manifest := range manifests {
		names = append(names, manifest.Metadata.Name)
	}

	return names
}
