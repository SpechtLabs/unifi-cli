package support

import (
	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
)

// ManifestFlags holds the flags that name the manifests a command reads.
type ManifestFlags struct {
	// Paths lists files, directories and "-" for standard input.
	Paths []string

	// Recursive descends into the subdirectories of a directory.
	Recursive bool
}

// AddManifestFlags declares -f/--filename and -R/--recursive on a command
// that reads manifests, such as `unifi apply` and `unifi diff`.
func AddManifestFlags(cmd *cobra.Command, flags *ManifestFlags) {
	cmd.Flags().StringArrayVarP(&flags.Paths, "filename", "f", nil, "manifest `file` or directory to read, repeatable; - reads standard input")
	cmd.Flags().BoolVarP(&flags.Recursive, "recursive", "R", false, "also read the subdirectories of a directory")

	_ = cmd.MarkFlagFilename("filename", "yaml", "yml", "json")
}

// Plans reads the manifests the flags name, sorts them by the site they
// target, and plans what makes each site match. It only reads from the
// controller.
func (scope *Scope) Plans(session app.Session, flags ManifestFlags, options manifest.PlanOptions) ([]manifest.Plan, humane.Error) {
	registry := scope.App.Registry()

	manifests, readErr := manifest.ReadSources(manifest.Sources{
		Paths:     flags.Paths,
		Recursive: flags.Recursive,
		Stdin:     scope.Cmd.InOrStdin(),
	}, registry)
	if readErr != nil {
		return nil, readErr
	}

	groups, groupErr := manifest.GroupBySite(manifests, session.Sites, session.Site)
	if groupErr != nil {
		return nil, groupErr
	}

	plans := make([]manifest.Plan, 0, len(groups))

	for _, group := range groups {
		plan, planErr := manifest.MakePlan(scope.Context(), session.Client, group.Site, registry, group.Manifests, options)
		if planErr != nil {
			return nil, planErr
		}

		plans = append(plans, plan)
	}

	return plans, nil
}

// Warn writes warnings to the diagnostics stream, one notice each.
func (scope *Scope) Warn(warnings ...string) {
	for _, warning := range warnings {
		scope.Note(notice.Warning(scope.Theme, warning).Render(scope.Width))
	}
}
