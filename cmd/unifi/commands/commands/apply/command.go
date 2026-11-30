// Package apply implements `unifi apply`: making one or more sites match a
// set of manifests, the way `kubectl apply -f` does.
//
//	command.go  the command
//	options.go  its collaborators
package apply

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	api "github.com/spechtlabs/unifi-cli/api/v1alpha1"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	planview "github.com/spechtlabs/unifi-cli/pkg/tui/views/plan"
)

// flags holds the flags of `unifi apply`.
type flags struct {
	manifests support.ManifestFlags
	prune     bool
	dryRun    bool
	force     bool
}

// siteReport is the structured outcome of applying to one site.
type siteReport struct {
	// Site is the site the results are for, in the shape a plan has it.
	Site api.Site `json:"site" yaml:"site"`

	// Results holds one result per object.
	Results []manifest.Result `json:"results" yaml:"results"`

	// Summary counts the outcomes.
	Summary manifest.Summary `json:"summary" yaml:"summary"`
}

// NewCommand returns `unifi apply`.
func NewCommand(options ...Option) *cobra.Command {
	cfg := newConfig(options...)
	applyFlags := &flags{}

	cmd := &cobra.Command{
		Use:   "apply -f <file|directory|->",
		Short: "Make the site match a set of manifests",
		Long: "Create and update configuration objects so that the site matches the\n" +
			"manifests in the given files, directories (.yaml, .yml, .json) or standard\n" +
			"input.\n\n" +
			"Objects are matched by kind and metadata.name. A manifest only states the\n" +
			"fields it cares about: fields it does not mention keep their value on the\n" +
			"controller. Applying is idempotent, so applying an export of a site changes\n" +
			"nothing.\n\n" +
			"A manifest's metadata.site selects the site; without it the site of the\n" +
			"current context (or `--site`) is used, so one set of files can configure\n" +
			"several sites.\n\n" +
			"`--prune` also deletes objects that exist on the site but in none of the\n" +
			"manifests, for the kinds the manifests contain. Deleting always asks for\n" +
			"confirmation unless `--yes` is given. `--dry-run` shows the plan and stops;\n" +
			"`unifi diff` does the same with an exit code for scripts.\n\n" +
			"Manifests reference other objects, such as a network's firewall zone or a\n" +
			"WiFi network's network, by their controller ID. Those IDs differ between\n" +
			"sites and controllers, so manifests with references are not portable yet:\n" +
			"apply refuses, before changing anything, to write a reference to an object\n" +
			"the target site does not have.\n\n" +
			"A manifest with a top-level field that no object of its kind on the site\n" +
			"has is refused before anything changes: that is nearly always a typo, and\n" +
			"the error suggests the field that was meant. `--force` sends it anyway.\n\n" +
			"`--output wide` also lists the objects that were left unchanged.",
		Example: "  unifi apply -f network.yaml\n" +
			"  unifi apply -f site/ --recursive --dry-run\n" +
			"  unifi apply -f site/ --recursive --prune\n" +
			"  unifi export networks | unifi apply -f - --site \"Lake House\"\n" +
			"  unifi apply -f site/ --yes --output json",
		GroupID: support.GroupConfig,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, cfg, applyFlags)
		},
	}

	support.AddManifestFlags(cmd, &applyFlags.manifests)
	support.AddYesFlag(cmd)
	cmd.Flags().BoolVar(&applyFlags.prune, "prune", false, "delete objects of the given kinds that no manifest names")
	cmd.Flags().BoolVar(&applyFlags.dryRun, "dry-run", false, "show what would change without changing it")
	cmd.Flags().BoolVar(&applyFlags.force, "force", false, "send fields that no object of a kind on the site has, instead of refusing them as typos")

	return cmd
}

// run plans, confirms and applies.
func run(cmd *cobra.Command, cfg *config, applyFlags *flags) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	defer scope.Working("Comparing with the controller").Stop()

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return sessionErr
	}

	plans, planErr := scope.Plans(session, applyFlags.manifests, manifest.PlanOptions{Prune: applyFlags.prune, Force: applyFlags.force})
	if planErr != nil {
		return planErr
	}

	scope.Warn(warningsOf(plans)...)

	total := totalOf(plans)
	viewOptions := planview.Options{Unchanged: scope.Wide()}

	if applyFlags.dryRun {
		return scope.Emit(plans, func() string {
			return planview.Render(scope.Theme, plans, scope.Width, viewOptions) + "\n\n" +
				notice.Info(scope.Theme, "Dry run: nothing was changed.", "Run the command again without `--dry-run` to apply.").Render(scope.Width)
		})
	}

	// The plan is shown only where a question follows it: with --yes, and
	// when nothing is deleted, the results alone tell what happened.
	if yes, _ := cmd.Flags().GetBool(support.FlagYes); total.Deleted > 0 && !yes {
		if !scope.Structured() {
			scope.Note(planview.Render(scope.Theme, plans, scope.Width, viewOptions))
		}

		if confirmErr := scope.Confirm(question(plans, total)); confirmErr != nil {
			return confirmErr
		}
	}

	outcomes, applyErr := applyPlans(scope, session, plans)

	if emitErr := scope.Emit(reports(outcomes), func() string {
		return planview.Results(scope.Theme, outcomes, scope.Width, viewOptions)
	}); emitErr != nil {
		return emitErr
	}

	if applyErr != nil {
		return applyErr
	}

	return nil
}

// applyPlans executes every plan and collects the outcomes. One site's
// failures do not stop the next site; the first failure is returned.
func applyPlans(scope *support.Scope, session app.Session, plans []manifest.Plan) ([]planview.Outcome, humane.Error) {
	outcomes := make([]planview.Outcome, 0, len(plans))

	var failure humane.Error

	for _, plan := range plans {
		results, applyErr := manifest.Apply(scope.Context(), session.Client, plan)
		if applyErr != nil && failure == nil {
			failure = applyErr
		}

		outcomes = append(outcomes, planview.Outcome{Site: plan.Site, Results: results})
	}

	return outcomes, failure
}

// reports returns the structured form of the outcomes.
func reports(outcomes []planview.Outcome) []siteReport {
	sites := make([]siteReport, 0, len(outcomes))

	for _, outcome := range outcomes {
		sites = append(sites, siteReport{
			Site:    outcome.Site,
			Results: outcome.Results,
			Summary: manifest.Summarize(outcome.Results),
		})
	}

	return sites
}

// totalOf sums what the plans would do.
func totalOf(plans []manifest.Plan) manifest.Summary {
	total := manifest.Summary{}

	for _, plan := range plans {
		total = total.Add(plan.Summary())
	}

	return total
}

// question words the confirmation of an apply that deletes objects.
func question(plans []manifest.Plan, total manifest.Summary) string {
	names := make([]string, 0, len(plans))

	for _, plan := range plans {
		if plan.Count(manifest.ActionDelete) > 0 {
			names = append(names, fmt.Sprintf("%q", plan.Site.Name))
		}
	}

	objects := "objects"
	if total.Deleted == 1 {
		objects = "object"
	}

	return fmt.Sprintf("Apply this plan and delete %d %s from %s?", total.Deleted, objects, strings.Join(names, ", "))
}

// warningsOf collects the warnings of every plan.
func warningsOf(plans []manifest.Plan) []string {
	warnings := []string{}

	for _, plan := range plans {
		warnings = append(warnings, plan.Warnings...)
	}

	return warnings
}
