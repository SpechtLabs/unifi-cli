package theme

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	tuitheme "github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// newEditCommand returns `unifi theme edit`.
func newEditCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "edit <theme>",
		Short: "Edit a theme of your own in your editor",
		Long: "Open a theme file of the themes directory in $VISUAL or $EDITOR.\n\n" +
			"You edit a copy. It is checked when the editor closes: a file that does\n" +
			"not parse, or whose dark or light variant has a mistake, is reported and\n" +
			"the theme stays as it was. Built-in themes cannot be edited: create a\n" +
			"theme that extends one with `unifi theme create <name> --extends <theme>`.",
		Example:           "  unifi theme edit homelab\n  EDITOR=\"code --wait\" unifi theme edit homelab",
		Args:              support.ExactArgs("theme"),
		ValidArgsFunction: completion.FirstArg(userThemes(opts)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runEdit(cmd, opts, args[0])
		},
	}
}

// newDeleteCommand returns `unifi theme delete`.
func newDeleteCommand(opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "delete <theme>",
		Aliases: []string{"rm", "remove"},
		Short:   "Delete a theme of your own",
		Long: "Delete a theme file from the themes directory. Built-in themes cannot be\n" +
			"deleted. When the deleted theme is the one in use, unifi-cli goes back to\n" +
			"the default theme.",
		Example:           "  unifi theme delete homelab\n  unifi theme delete homelab --yes",
		Args:              support.ExactArgs("theme"),
		ValidArgsFunction: completion.FirstArg(userThemes(opts)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDelete(cmd, opts, args[0])
		},
	}

	support.AddYesFlag(cmd)

	return cmd
}

// userThemes completes the names of the themes in the themes directory.
func userThemes(opts *options) completion.Func {
	return func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		names := []string{}

		for _, entry := range opts.application.ThemeCatalog().Entries() {
			if !entry.Builtin {
				names = append(names, entry.Name)
			}
		}

		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

// userThemeFile returns the file of a theme of the user's. A built-in theme
// and a theme that does not exist are refused with what to do instead.
func userThemeFile(opts *options, name, verb string) (string, humane.Error) {
	path := filepath.Join(opts.themesDir, name+themeExtension)

	if _, statErr := os.Stat(path); statErr == nil {
		return path, nil
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return "", humane.Wrap(statErr, fmt.Sprintf("The theme file %q cannot be read.", path),
			"Check the permissions of the themes directory.")
	}

	for _, entry := range opts.application.ThemeCatalog().Entries() {
		if entry.Name == name && entry.Builtin {
			return "", humane.New(fmt.Sprintf("%q is a built-in theme and cannot be %s.", name, verb),
				fmt.Sprintf("Create a theme of your own that extends it: `unifi theme create <name> --extends %s`.", name))
		}
	}

	return "", humane.New(fmt.Sprintf("You have no theme named %q.", name),
		"List the themes with `unifi theme get`; yours are marked as user themes.",
		fmt.Sprintf("Create it with `unifi theme create %s`.", name))
}

// runEdit opens a copy of the theme file in the editor and replaces the
// file when the result is a valid theme.
func runEdit(cmd *cobra.Command, opts *options, name string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	path, fileErr := userThemeFile(opts, name, "edited")
	if fileErr != nil {
		return fileErr
	}

	original, readErr := os.ReadFile(path) //nolint:gosec // G304: a file of the user's themes directory, named by the user
	if readErr != nil {
		return humane.Wrap(readErr, fmt.Sprintf("The theme file %q cannot be read.", path), "Check its permissions.")
	}

	draft, draftErr := os.CreateTemp(opts.themesDir, ".edit-*"+themeExtension)
	if draftErr != nil {
		return humane.Wrap(draftErr, "No working copy of the theme could be created.",
			fmt.Sprintf("Check that the directory %q is writable.", opts.themesDir))
	}

	defer func() { _ = os.Remove(draft.Name()) }()

	_, writeErr := draft.Write(original)
	if closeErr := draft.Close(); writeErr != nil || closeErr != nil {
		return humane.Wrap(errors.Join(writeErr, closeErr), "The working copy of the theme could not be written.",
			fmt.Sprintf("Check that the directory %q is writable.", opts.themesDir))
	}

	if editErr := opts.editor(cmd, draft.Name()); editErr != nil {
		return editErr
	}

	edited, editedErr := os.ReadFile(draft.Name())
	if editedErr != nil {
		return humane.Wrap(editedErr, "The edited theme could not be read back.", "Run the command again.")
	}

	if string(edited) == string(original) {
		return scope.Done("The theme %q was not changed.", name)
	}

	if checkErr := checkTheme(edited, name); checkErr != nil {
		return humane.Wrap(checkErr, fmt.Sprintf("The edit was not saved, so the theme %q is as it was.", name),
			"Run `unifi theme edit "+name+"` again and correct the reported line.")
	}

	if replaceErr := support.ReplaceFile(path, edited); replaceErr != nil {
		return replaceErr
	}

	return scope.Success(support.Result{Status: "ok", Message: fmt.Sprintf("Saved the theme %q.", name)},
		fmt.Sprintf("Saved the theme %q.", name), "See it with `unifi theme preview "+name+"`.")
}

// checkTheme parses a theme file and resolves both of its variants. A theme
// that extends another one is checked on its own tokens only.
func checkTheme(data []byte, name string) humane.Error {
	definition, parseErr := tuitheme.Parse(data)
	if parseErr != nil {
		return parseErr
	}

	if definition.Extends != "" {
		return nil
	}

	if definition.Name == "" {
		definition.Name = name
	}

	for _, scheme := range []tuitheme.Scheme{tuitheme.Dark, tuitheme.Light} {
		if _, resolveErr := definition.Resolve(scheme); resolveErr != nil {
			return resolveErr
		}
	}

	return nil
}

// runDelete removes a theme file after confirmation.
func runDelete(cmd *cobra.Command, opts *options, name string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	path, fileErr := userThemeFile(opts, name, "deleted")
	if fileErr != nil {
		return fileErr
	}

	if confirmErr := scope.ConfirmWith(opts.prompter, fmt.Sprintf("Delete the theme %q?", name)); confirmErr != nil {
		return confirmErr
	}

	if removeErr := os.Remove(path); removeErr != nil {
		return humane.Wrap(removeErr, fmt.Sprintf("The theme file %q could not be deleted.", path),
			"Check the permissions of the themes directory.")
	}

	hints := []string{}

	// A deleted theme that is still configured would fail every command's
	// theme lookup: the preference goes back to the default.
	file, loadErr := opts.application.Config(scope.Context())
	if loadErr == nil && file.Preferences.Theme == name {
		file.Preferences.Theme = tuitheme.DefaultName

		if saveErr := opts.application.SaveConfig(scope.Context(), file); saveErr != nil {
			return saveErr
		}

		hints = append(hints, fmt.Sprintf("It was the theme in use: unifi-cli now uses %q.", tuitheme.DefaultName))
	}

	return scope.Success(support.Result{Status: "ok", Message: fmt.Sprintf("Deleted the theme %q.", name)},
		fmt.Sprintf("Deleted the theme %q.", name), hints...)
}
