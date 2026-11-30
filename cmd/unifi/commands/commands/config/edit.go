package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
)

// rejectedSuffix is appended to the configuration file's name to keep an
// edit that failed validation.
const rejectedSuffix = ".rejected"

// newEditCommand returns `unifi config edit`.
func newEditCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "edit",
		Short: "Open the configuration file in your editor",
		Long: "Open the configuration file in your editor and validate it when the\n" +
			"editor exits.\n\n" +
			"The editor is taken from $VISUAL, then $EDITOR, and falls back to vi. You\n" +
			"edit a copy: the configuration file is replaced, in one step, only when\n" +
			"the copy validates. Otherwise the file stays as it was, the error is\n" +
			"shown, and the rejected text is saved next to the file with\n" +
			"the suffix " + rejectedSuffix + " so nothing you typed is lost. When no\n" +
			"configuration file exists yet, the commented starter configuration of\n" +
			"`unifi config init` is opened.",
		Example: "  unifi config edit\n" +
			"  EDITOR='code --wait' unifi config edit",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runEdit(cmd, opts)
		},
	}
}

// runEdit opens the editor on a copy of the configuration file and replaces
// the file, in one step, only when the edited copy validates. The live file
// is never half-written and never holds a configuration that does not load.
func runEdit(cmd *cobra.Command, opts *options) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	path := opts.configFile

	before, existed, readErr := readConfig(path)
	if readErr != nil {
		return readErr
	}

	if !existed {
		before = []byte(starter(currentOrDefault(scope.Context(), opts.application)))
	}

	draft, draftErr := writeDraft(before)
	if draftErr != nil {
		return draftErr
	}

	defer func() { _ = os.Remove(draft) }()

	if editErr := opts.editor(scope.Context(), cmd, draft); editErr != nil {
		return humane.Wrap(editErr, "The editor did not exit cleanly, so the configuration was left unchanged.",
			"Set $VISUAL or $EDITOR to the editor to use, for example `EDITOR=nano unifi config edit`.",
			"Editors that return immediately need a wait flag, such as `code --wait`.")
	}

	edited, _, rereadErr := readConfig(draft)
	if rereadErr != nil {
		return rereadErr
	}

	if bytes.Equal(edited, before) {
		return scope.Done("The configuration was not changed.")
	}

	if _, parseErr := parse(opts.application, edited); parseErr != nil {
		rejected := path + rejectedSuffix
		advice := []string{"Run `unifi config edit` again to retry."}

		if keepErr := support.ReplaceFile(rejected, edited); keepErr == nil {
			advice = append(advice, fmt.Sprintf("Your rejected edit was kept in %s.", rejected))
		}

		return humane.Wrap(parseErr, "The edited configuration is not valid, so the configuration was left as it was.", advice...)
	}

	if replaceErr := support.ReplaceFile(path, edited); replaceErr != nil {
		return replaceErr
	}

	return scope.Done("Saved the configuration to %s.", path)
}

// writeDraft stores the text the editor opens in a temporary file that only
// the user can read.
func writeDraft(content []byte) (string, humane.Error) {
	draft, createErr := os.CreateTemp("", "unifi_config_*.yaml")
	if createErr != nil {
		return "", humane.Wrap(createErr, "A temporary file for the editor could not be created.",
			"Check that the temporary directory ($TMPDIR) is writable.")
	}

	defer func() { _ = draft.Close() }()

	if _, writeErr := draft.Write(content); writeErr != nil {
		_ = os.Remove(draft.Name())

		return "", humane.Wrap(writeErr, "The temporary file for the editor could not be written.",
			"Check that the temporary directory ($TMPDIR) has free space.")
	}

	return draft.Name(), nil
}

// currentOrDefault returns the loaded configuration, or the default one when
// it cannot be loaded.
func currentOrDefault(ctx context.Context, application *app.App) appconfig.File {
	file, loadErr := application.Config(ctx)
	if loadErr != nil {
		return appconfig.Default()
	}

	return file
}

// readConfig reads the configuration file and reports whether it exists.
func readConfig(path string) (data []byte, existed bool, failure humane.Error) {
	data, readErr := os.ReadFile(path) //nolint:gosec // G304: the path is the user's own configuration file
	if errors.Is(readErr, fs.ErrNotExist) {
		return nil, false, nil
	}

	if readErr != nil {
		return nil, false, humane.Wrap(readErr, fmt.Sprintf("The configuration file %q could not be read.", path),
			"Check the file's permissions.",
			fmt.Sprintf("Point unifi-cli at another file with the %s environment variable.", appconfig.EnvConfigFile))
	}

	return data, true, nil
}

// environmentEditor returns the Editor that runs the user's editor through
// the launcher every command shares.
func environmentEditor(application *app.App) Editor {
	launch := support.EnvironmentEditor(application)

	return func(_ context.Context, cmd *cobra.Command, path string) error {
		if launchErr := launch(cmd, path); launchErr != nil {
			return launchErr
		}

		return nil
	}
}
