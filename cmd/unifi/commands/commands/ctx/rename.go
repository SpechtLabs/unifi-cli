package ctx

import (
	"fmt"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	contextsview "github.com/spechtlabs/unifi-cli/pkg/tui/views/contexts"
)

// flagEntries is the flag that renames the account and the controller of a
// context along with it.
const flagEntries = "entries"

// newRenameCommand returns `unifi ctx rename`.
func newRenameCommand(opts *options) *cobra.Command {
	entries := false

	cmd := &cobra.Command{
		Use:     "rename <old> <new>",
		Aliases: []string{"mv"},
		Short:   "Rename a context",
		Long: "Rename a context. It stays the current context when it was.\n\n" +
			"`unifi login` names the account and the controller of a context after\n" +
			"it. When they still carry the old name and no other context uses them,\n" +
			"they can be renamed along: on a terminal you are asked, in scripts pass\n" +
			"--entries. The API key moves with the account in the credential store.",
		Example: "  unifi ctx rename dream-machine-pro-max home\n" +
			"  unifi ctx rename 192.168.1.1 home --entries",
		Args:              support.ExactArgs("old", "new"),
		ValidArgsFunction: completion.FirstArg(completion.Contexts(opts.application)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRename(cmd, opts, args[0], args[1], entries)
		},
	}

	cmd.Flags().BoolVar(&entries, flagEntries, false, "also rename the account and the controller named after the context, when only it uses them")

	return cmd
}

// runRename renames a context and, when asked to, the entries named after it.
func runRename(cmd *cobra.Command, opts *options, from, to string, entries bool) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	if strings.TrimSpace(to) == "" || strings.ContainsAny(to, " \t/") {
		return humane.New("A context name cannot be empty or contain spaces or slashes.",
			"Pass a short name, for example `unifi ctx rename "+from+" home`.")
	}

	file, loadErr := support.EditableConfig(scope.Context(), opts.application)
	if loadErr != nil {
		return loadErr
	}

	selected, findErr := find(file, from)
	if findErr != nil {
		return findErr
	}

	if renameErr := file.RenameContext(from, to); renameErr != nil {
		return renameErr
	}

	renamed, _ := file.Context(to)

	renamed, movedAccount, hints := renameEntries(scope, opts, &file, selected, renamed, entries)

	if saveErr := saveRenamed(scope, opts, file, movedAccount, to); saveErr != nil {
		return saveErr
	}

	if movedAccount != "" {
		if deleteErr := opts.application.Credentials().Delete(scope.Context(), movedAccount); deleteErr != nil && !credential.IsNotFound(deleteErr) {
			hints = append(hints, fmt.Sprintf("The old entry of the account %q is still in the credential store.", movedAccount))
		}

		opts.application.ForgetSecrets()
	}

	return scope.Success(contextsview.EntryOf(renamed, file), fmt.Sprintf("Renamed the context %q to %q.", from, to), hints...)
}

// renameEntries renames the context's own account and controller in the
// configuration when the user wants that. It returns the context as it is
// now, the old name of an account that was renamed, and what to tell.
func renameEntries(scope *support.Scope, opts *options, file *config.File, selected, renamed config.Context, entries bool) (config.Context, string, []string) {
	hints := []string{}
	to := renamed.Name

	// Why an entry keeps its name is worked out before anything is renamed.
	if entries {
		hints = keptNotes(*file, selected, to)
	}

	own := ownEntries(*file, selected, to)
	if !own.any() || !wantsEntries(scope, opts, own, selected.Name, to, entries) {
		return renamed, "", hints
	}

	movedAccount := ""

	if own.controller {
		renameController(file, selected.Controller, to)
		renamed.Controller = to
		hints = append(hints, fmt.Sprintf("Renamed the controller %q to %q as well.", selected.Controller, to))
	}

	if own.account {
		movedAccount = selected.Account
		renameAccount(file, selected.Account, to)
		renamed.Account = to
		hints = append(hints, fmt.Sprintf("Renamed the account %q to %q as well; its API key moved with it.", selected.Account, to))
	}

	file.SetContext(renamed)

	return renamed, movedAccount, hints
}

// saveRenamed stores the key of a renamed account under its new name and
// saves the configuration. The key is copied first and the old entry is
// deleted by the caller afterwards, so that a failure at any point leaves a
// context that works: either the old configuration with the old key, or the
// new one with the new key.
func saveRenamed(scope *support.Scope, opts *options, file config.File, movedAccount, to string) humane.Error {
	if movedAccount != "" {
		if moveErr := copySecret(scope, opts, movedAccount, to); moveErr != nil {
			return moveErr
		}
	}

	saveErr := opts.application.SaveConfig(scope.Context(), file)
	if saveErr != nil && movedAccount != "" {
		_ = opts.application.Credentials().Delete(scope.Context(), to)
	}

	return saveErr
}

// owned tells which entries of a context can be renamed along with it.
type owned struct {
	account, controller bool
}

// any reports whether there is anything to rename along.
func (own owned) any() bool {
	return own.account || own.controller
}

// ownEntries finds the entries that carry the context's old name, are used
// by no other context, and whose new name is free.
func ownEntries(file config.File, selected config.Context, to string) owned {
	return owned{
		account:    keptAccount(file, selected, to) == "",
		controller: keptController(file, selected, to) == "",
	}
}

// keptAccount says why the account of a renamed context keeps its name, or
// "" when it can be renamed along.
func keptAccount(file config.File, selected config.Context, to string) string {
	if selected.Account != selected.Name {
		return "it is not named after the context"
	}

	for _, other := range file.Contexts {
		if other.Name != to && other.Account == selected.Account {
			return fmt.Sprintf("the context %q uses it as well", other.Name)
		}
	}

	if _, taken := file.Account(to); taken {
		return fmt.Sprintf("an account named %q exists already", to)
	}

	return ""
}

// keptController says why the controller of a renamed context keeps its
// name, or "" when it can be renamed along.
func keptController(file config.File, selected config.Context, to string) string {
	if selected.Controller != selected.Name {
		return "it is not named after the context"
	}

	for _, other := range file.Contexts {
		if other.Name != to && other.Controller == selected.Controller {
			return fmt.Sprintf("the context %q uses it as well", other.Name)
		}
	}

	if _, taken := file.Controller(to); taken {
		return fmt.Sprintf("a controller named %q exists already", to)
	}

	return ""
}

// keptNotes tells, for a rename with --entries, which entries kept their
// name and why: asking for something that then silently does not happen
// leaves the user guessing.
func keptNotes(file config.File, selected config.Context, to string) []string {
	notes := []string{}

	if reason := keptAccount(file, selected, to); reason != "" {
		notes = append(notes, fmt.Sprintf("The account %q keeps its name: %s.", selected.Account, reason))
	}

	if reason := keptController(file, selected, to); reason != "" {
		notes = append(notes, fmt.Sprintf("The controller %q keeps its name: %s.", selected.Controller, reason))
	}

	return notes
}

// wantsEntries decides whether the entries are renamed along: the flag, or
// the answer on a terminal. Scripts without the flag keep the entries.
func wantsEntries(scope *support.Scope, opts *options, own owned, from, to string, flag bool) bool {
	if flag {
		return true
	}

	prompter := scope.Prompter(opts.prompter)
	if prompter == nil {
		return false
	}

	what := "account and the controller"

	switch {
	case !own.controller:
		what = "account"
	case !own.account:
		what = "controller"
	}

	answer, askErr := prompter.Confirm(scope.Context(), support.ConfirmRequest{
		Title:   fmt.Sprintf("Also rename the %s %q to %q?", what, from, to),
		Default: true,
	})

	return askErr == nil && answer
}

// renameController renames a controller entry.
func renameController(file *config.File, from, to string) {
	for index := range file.Controllers {
		if file.Controllers[index].Name == from {
			file.Controllers[index].Name = to
		}
	}
}

// renameAccount renames an account entry.
func renameAccount(file *config.File, from, to string) {
	for index := range file.Accounts {
		if file.Accounts[index].Name == from {
			file.Accounts[index].Name = to
		}
	}
}

// copySecret stores an account's secret under its new name. The old entry
// is deleted by the caller once the configuration is saved.
func copySecret(scope *support.Scope, opts *options, from, to string) humane.Error {
	secret, getErr := opts.application.Credentials().Get(scope.Context(), from)
	if getErr != nil {
		if credential.IsNotFound(getErr) {
			return nil
		}

		return humane.Wrap(getErr, fmt.Sprintf("The API key of the account %q could not be read, so nothing was renamed.", from),
			"Run the command again without `--"+flagEntries+"` to rename only the context.")
	}

	if _, storeErr := support.StoreSecret(scope.Context(), opts.application, to, secret); storeErr != nil {
		return humane.Wrap(storeErr, fmt.Sprintf("The API key could not be stored under the account %q, so nothing was renamed.", to),
			"Run the command again without `--"+flagEntries+"` to rename only the context.")
	}

	return nil
}
