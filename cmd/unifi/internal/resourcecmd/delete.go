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
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/manifest"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
)

// newDeleteCommand returns `delete <name>...`.
func newDeleteCommand(config *config) *cobra.Command {
	descriptor := config.descriptor

	cmd := &cobra.Command{
		Use:     fmt.Sprintf("delete <%s>...", config.argument),
		Aliases: []string{"rm"},
		Short:   fmt.Sprintf("Delete one or more %s", descriptor.HumanPlural()),
		Long: fmt.Sprintf("Delete one or more %s after confirmation.\n\n", descriptor.HumanPlural()) +
			"Every name is checked before anything is deleted, so a typo deletes\n" +
			"nothing. Pass `--yes` to skip the confirmation, as scripts must.\n" +
			"When several objects share a name, `--id` picks the one to delete.",
		Example: config.example(
			"delete "+config.quotedName(),
			"delete "+config.quotedName()+" --yes",
		),
		Args: func(cmd *cobra.Command, args []string) error {
			if id, _ := cmd.Flags().GetString(flagID); len(args) > 0 || id != "" {
				return nil
			}

			return humane.New(fmt.Sprintf("`%s` takes at least one argument: <%s>.", cmd.CommandPath(), config.argument),
				fmt.Sprintf("Run `%s --help` for examples.", cmd.CommandPath()))
		},
		ValidArgsFunction: completion.ResourceArgs(config.application, descriptor),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDelete(cmd, config, args)
		},
	}

	support.AddYesFlag(cmd)
	addIDFlag(cmd)
	config.addKeyFlags(cmd)

	return cmd
}

// runDelete deletes the named objects after confirmation.
func runDelete(cmd *cobra.Command, config *config, references []string) error {
	scope, scopeErr := support.Begin(cmd, config.application)
	if scopeErr != nil {
		return scopeErr
	}

	defer scope.Working("Looking up what to delete").Stop()

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return sessionErr
	}

	// Names, identifiers and the markers of protected objects are all a
	// deletion needs to know.
	manifests, listErr := config.summaries(scope.Context(), session)
	if listErr != nil {
		return listErr
	}

	selectors, selectErr := deleteSelectors(cmd, references)
	if selectErr != nil {
		return selectErr
	}

	doomed, pickErr := config.pickAll(scope.Context(), session, manifests, selectors)
	if pickErr != nil {
		return pickErr
	}

	if confirmErr := scope.Confirm(config.deleteQuestion(doomed, session.Site.Name)); confirmErr != nil {
		return confirmErr
	}

	for index, target := range doomed {
		if deleteErr := session.Client.DeleteResource(scope.Context(), session.Site, config.descriptor, target.Metadata.ID); deleteErr != nil {
			return humane.Wrap(deleteErr,
				fmt.Sprintf("The %s could not be deleted; %d of %d were deleted before it.", config.label(target.Metadata.Name), index, len(doomed)),
				fmt.Sprintf("Check what is left with `%s get`.", config.path()))
		}
	}

	if len(doomed) == 1 {
		return scope.Acted(config.acted(support.StatusOK, verbDelete, doomed[0], nil, fmt.Sprintf("Deleted the %s.", config.label(doomed[0].Metadata.Name))))
	}

	// Several objects are one line for people and one result each for
	// programs.
	results := make([]support.ActionResult, 0, len(doomed))
	for _, target := range doomed {
		results = append(results, config.acted(support.StatusOK, verbDelete, target, nil, fmt.Sprintf("Deleted the %s.", config.label(target.Metadata.Name))))
	}

	return scope.Emit(results, func() string {
		message := fmt.Sprintf("Deleted %d %s: %s.", len(doomed), config.descriptor.HumanPlural(), strings.Join(quotedNames(doomed), ", "))

		return notice.Success(scope.Theme, message).Render(scope.Width)
	})
}

// pickAll resolves every selector to an object that may be deleted, once
// each. It fails before anything is deleted when one cannot be resolved.
func (config *config) pickAll(ctx context.Context, session app.Session, manifests []api.Manifest, selectors []selector) ([]api.Manifest, humane.Error) {
	picked := make([]api.Manifest, 0, len(selectors))

	for _, selected := range selectors {
		found, pickErr := config.pick(ctx, session, manifests, selected)
		if pickErr != nil {
			return nil, pickErr
		}

		if guardErr := config.mutable(found); guardErr != nil {
			return nil, guardErr
		}

		if manifest.IsUndeletable(found) {
			return nil, humane.New(
				fmt.Sprintf("The %s cannot be deleted: the controller needs it to exist.", config.label(found.Metadata.Name)),
				fmt.Sprintf("Change it instead with `%s set %s --set <path>=<value>`.", config.path(), shellQuote(found.Metadata.Name)),
				fmt.Sprintf("Disable or repurpose it if it is in the way; `%s describe %s` shows its fields.", config.path(), shellQuote(found.Metadata.Name)))
		}

		if !slices.ContainsFunc(picked, func(other api.Manifest) bool { return other.Metadata.ID == found.Metadata.ID }) {
			picked = append(picked, found)
		}
	}

	return picked, nil
}

// deleteSelectors turns the arguments and --id into one selector per object.
// --id picks one object, so it goes with at most one name.
func deleteSelectors(cmd *cobra.Command, references []string) ([]selector, humane.Error) {
	id, _ := cmd.Flags().GetString(flagID)
	if id == "" && len(references) != 1 {
		selectors := make([]selector, 0, len(references))
		for _, reference := range references {
			selectors = append(selectors, selector{reference: reference, doomed: true})
		}

		return selectors, nil
	}

	if id != "" && len(references) > 1 {
		return nil, humane.New("`--id` picks one object, but several names were given.",
			"Pass `--id` alone, or with the one name it belongs to.",
			"Delete the other objects in a second command.")
	}

	selected := selectorOf(cmd, references)
	selected.doomed = true

	return []selector{selected}, nil
}

// deleteQuestion words the confirmation of a deletion.
func (config *config) deleteQuestion(doomed []api.Manifest, site string) string {
	if len(doomed) == 1 {
		return fmt.Sprintf("Delete the %s from site %q?", config.label(doomed[0].Metadata.Name), site)
	}

	return fmt.Sprintf("Delete %d %s from site %q: %s?", len(doomed), config.descriptor.HumanPlural(), site, strings.Join(quotedNames(doomed), ", "))
}

// quotedNames returns the quoted names of manifests.
func quotedNames(manifests []api.Manifest) []string {
	names := make([]string, 0, len(manifests))
	for _, document := range manifests {
		names = append(names, fmt.Sprintf("%q", document.Metadata.Name))
	}

	return names
}
