package completion

import (
	"context"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/resource"
)

// ResourceArgs completes every positional argument with the names of the
// objects of a configuration kind, leaving out the ones already given. Use
// it for verbs that take several objects, such as `delete`.
func ResourceArgs(application *app.App, descriptor resource.Descriptor) Func {
	names := Resources(application, descriptor)

	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		candidates, directive := names(cmd, args, toComplete)

		// A candidate may carry a description after a tab.
		remaining := slices.DeleteFunc(candidates, func(candidate string) bool {
			name, _, _ := strings.Cut(candidate, "\t")

			return slices.ContainsFunc(args, func(given string) bool { return strings.EqualFold(given, name) })
		})

		return remaining, directive
	}
}

// SpecPaths completes the dotted field paths of a configuration kind, as
// `--unset` takes them. When the object is already named on the command
// line, as in `settings set ntp --unset <Tab>`, only that object's fields
// are offered; otherwise the fields of every object of the kind.
func SpecPaths(application *app.App, descriptor resource.Descriptor) Func {
	return func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		return specPaths(cmd, application, descriptor, args), cobra.ShellCompDirectiveNoFileComp
	}
}

// SpecAssignments completes the `path=` part of a `--set path=value`
// assignment and leaves the cursor after the equals sign.
func SpecAssignments(application *app.App, descriptor resource.Descriptor) Func {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if strings.Contains(toComplete, "=") {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}

		paths := specPaths(cmd, application, descriptor, args)
		for index, path := range paths {
			paths[index] = path + "="
		}

		return paths, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
	}
}

// specPaths collects the field paths of the object named by the first
// argument, or, when none is named or known, of every object of the kind.
// They are sorted.
func specPaths(cmd *cobra.Command, application *app.App, descriptor resource.Descriptor, args []string) []string {
	named := ""
	if len(args) > 0 {
		named = strings.ToLower(args[0])
	}

	kind := "paths\x00" + string(descriptor.Kind) + "\x00" + named

	return siteCandidates(cmd, application, kind, func(ctx context.Context, session app.Session) ([]string, bool) {
		manifests, listErr := session.Client.ListResources(ctx, session.Site, descriptor)
		if listErr != nil {
			return nil, false
		}

		selected := slices.DeleteFunc(slices.Clone(manifests), func(object api.Manifest) bool {
			return !strings.EqualFold(object.Metadata.Name, named)
		})
		if len(selected) == 0 {
			selected = manifests
		}

		paths := []string{}
		for _, object := range selected {
			paths = append(paths, manifest.Paths(object.Spec)...)
		}

		slices.Sort(paths)

		return slices.Compact(paths), true
	})
}

// KindNames completes the configuration kinds by the name users know them
// under: the command that manages them, with dashes for spaces, as
// `unifi export` and `unifi resources get` accept it.
func KindNames(application *app.App) Func {
	return func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		descriptors := application.Registry().All()
		names := make([]string, 0, len(descriptors))

		for _, descriptor := range descriptors {
			names = append(names, describe(descriptor.Slug(), descriptor.Description))
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}
