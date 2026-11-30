package ctx

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	contextsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/contexts"
)

// questionContext is the title of the context picker.
const questionContext = "Which context do you want to use?"

// newUseCommand returns `unifi ctx use`.
func newUseCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:     "use [context]",
		Aliases: []string{"switch"},
		Short:   "Switch the current context",
		Long: "Make a context the current one: every command acts on it unless\n" +
			"`--context` names another. Without an argument, on a terminal, pick the\n" +
			"context from a list.",
		Example: "  unifi ctx use home\n" +
			"  unifi ctx use",
		Args:              support.RangeArgs(0, "context"),
		ValidArgsFunction: completion.FirstArg(completion.Contexts(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUse(cmd, opts, args)
		},
	}
}

// runUse switches the current context.
func runUse(cmd *cobra.Command, opts *options, args []string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	file, loadErr := support.EditableConfig(scope.Context(), opts.application)
	if loadErr != nil {
		return loadErr
	}

	var name string

	if len(args) == 1 {
		name = args[0]
	} else {
		picked, pickErr := pick(scope, opts, file)
		if pickErr != nil {
			return pickErr
		}

		name = picked
	}

	context, findErr := find(file, name)
	if findErr != nil {
		return findErr
	}

	file.CurrentContext = context.Name

	if saveErr := opts.application.SaveConfig(scope.Context(), file); saveErr != nil {
		return saveErr
	}

	entry := contextsview.EntryOf(context, file)
	message := fmt.Sprintf("Switched to the context %q.", entry.Name)

	if entry.Site != "" {
		message = fmt.Sprintf("Switched to the context %q (site %s).", entry.Name, entry.Site)
	}

	return scope.Success(entry, message)
}

// pick asks which context to use.
func pick(scope *support.Scope, opts *options, file config.File) (string, humane.Error) {
	entries := contextsview.Entries(file)

	if len(entries) == 0 {
		return "", humane.New("There are no contexts to switch to.",
			"Sign in with `unifi login` to create your first context.")
	}

	prompter := scope.Prompter(opts.prompter)
	if prompter == nil {
		return "", humane.New("`unifi ctx use` needs the name of a context, and no terminal is attached to pick one.",
			"Pass the name: `unifi ctx use <context>`.",
			fmt.Sprintf("Known contexts: %s.", strings.Join(file.ContextNames(), ", ")))
	}

	request := support.SelectRequest{Title: questionContext}

	for index, entry := range entries {
		detail := entry.Controller
		if entry.Site != "" {
			detail += " " + scope.Theme.Glyphs.Separator + " " + entry.Site
		}

		if entry.Current {
			detail += " " + scope.Theme.Glyphs.Separator + " current"
			request.Selected = index
		}

		request.Choices = append(request.Choices, support.Choice{Label: entry.Name, Detail: detail})
	}

	chosen, askErr := prompter.Select(scope.Context(), request)
	if askErr != nil {
		return "", askErr
	}

	return entries[chosen].Name, nil
}
