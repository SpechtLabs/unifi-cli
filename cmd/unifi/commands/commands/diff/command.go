// Package diff implements `unifi diff`: showing what `unifi apply` would
// change, with an exit code scripts can branch on, the way `kubectl diff`
// does.
//
//	command.go  the command
//	options.go  its collaborators
package diff

import (
	"slices"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	planview "github.com/spechtlabs/unifi-cli/pkg/tui/views/plan"
)

// flags holds the flags of `unifi diff`.
type flags struct {
	manifests support.ManifestFlags
	prune     bool
	force     bool
}

// NewCommand returns `unifi diff`.
func NewCommand(options ...Option) *cobra.Command {
	cfg := newConfig(options...)
	diffFlags := &flags{}

	cmd := &cobra.Command{
		Use:   "diff -f <file|directory|->",
		Short: "Show what apply would change",
		Long: "Compare the manifests in the given files, directories or standard input\n" +
			"with the site and show what `unifi apply` would do, without changing\n" +
			"anything: `+` objects it would create, `~` objects it would update with\n" +
			"each differing field as old → new, and with `--prune` the `-` objects it\n" +
			"would delete.\n\n" +
			"Exit codes: 0 when the site already matches, 2 when there are\n" +
			"differences, 1 when the comparison failed. That makes drift detection a\n" +
			"one-liner in CI.\n\n" +
			"`--output wide` also lists the objects that are in sync.",
		Example: "  unifi diff -f network.yaml\n" +
			"  unifi diff -f site/ --recursive --prune\n" +
			"  unifi export | unifi diff -f - --context lake\n" +
			"  unifi diff -f site/ -R || echo \"the site has drifted\"",
		GroupID: support.GroupConfig,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, cfg, diffFlags)
		},
	}

	support.AddManifestFlags(cmd, &diffFlags.manifests)
	cmd.Flags().BoolVar(&diffFlags.prune, "prune", false, "also show the objects that apply --prune would delete")
	cmd.Flags().BoolVar(&diffFlags.force, "force", false, "accept fields that no object of a kind on the site has, instead of refusing them as typos")

	return cmd
}

// run plans and renders the plan as a diff.
func run(cmd *cobra.Command, cfg *config, diffFlags *flags) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	defer scope.Working("Comparing with the controller").Stop()

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return sessionErr
	}

	plans, planErr := scope.Plans(session, diffFlags.manifests, manifest.PlanOptions{Prune: diffFlags.prune, Force: diffFlags.force})
	if planErr != nil {
		return planErr
	}

	for _, plan := range plans {
		scope.Warn(plan.Warnings...)
	}

	if emitErr := scope.Emit(plans, func() string {
		return planview.Render(scope.Theme, plans, scope.Width, planview.Options{Fields: true, Unchanged: scope.Wide()})
	}); emitErr != nil {
		return emitErr
	}

	if slices.ContainsFunc(plans, manifest.Plan.Changed) {
		return support.ExitCodeError{Code: support.ExitChanges}
	}

	return nil
}
