package completion

import (
	"context"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// ResourceArgs completes every positional argument with the names of the
// objects of a configuration kind, leaving out the ones already given. Use
// it for verbs that take several objects, such as `delete`.
func ResourceArgs(application *app.App, descriptor resource.Descriptor) Func {
	names := Resources(application, descriptor)

	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		candidates, directive := names(cmd, args, toComplete)

		remaining := slices.DeleteFunc(candidates, func(candidate string) bool {
			return slices.ContainsFunc(args, func(given string) bool { return strings.EqualFold(given, candidate) })
		})

		return remaining, directive
	}
}

// SpecPaths completes the dotted field paths of a configuration kind, as
// `--unset` takes them. The paths come from the kind's existing objects.
func SpecPaths(application *app.App, descriptor resource.Descriptor) Func {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		return specPaths(cmd, application, descriptor), cobra.ShellCompDirectiveNoFileComp
	}
}

// SpecAssignments completes the `path=` part of a `--set path=value`
// assignment and leaves the cursor after the equals sign.
func SpecAssignments(application *app.App, descriptor resource.Descriptor) Func {
	return func(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if strings.Contains(toComplete, "=") {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		paths := specPaths(cmd, application, descriptor)
		for index, path := range paths {
			paths[index] = path + "="
		}

		return paths, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
	}
}

// specPaths collects the field paths the objects of a kind use, sorted.
func specPaths(cmd *cobra.Command, application *app.App, descriptor resource.Descriptor) []string {
	ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
	defer cancel()

	session, sessionErr := application.Session(ctx, selection(cmd))
	if sessionErr != nil {
		return nil
	}

	manifests, listErr := session.Client.ListResources(ctx, session.Site, descriptor)
	if listErr != nil {
		return nil
	}

	seen := map[string]bool{}
	for _, manifest := range manifests {
		collectPaths("", manifest.Spec, seen)
	}

	paths := make([]string, 0, len(seen))
	for path := range seen {
		paths = append(paths, path)
	}

	slices.Sort(paths)

	return paths
}

// collectPaths records the path of every leaf below a spec tree.
func collectPaths(prefix string, tree map[string]any, seen map[string]bool) {
	for key, value := range tree {
		path := key
		if prefix != "" {
			path = prefix + "." + key
		}

		if object, isObject := value.(map[string]any); isObject && len(object) > 0 {
			collectPaths(path, object, seen)
			continue
		}

		seen[path] = true
	}
}
