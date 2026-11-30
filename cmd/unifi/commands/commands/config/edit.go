package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	appconfig "github.com/spechtlabs/unifi-cli/pkg/config"
)

// The permissions of the configuration file and its directory: the file
// names accounts and controllers, so only the owner may read it.
const (
	filePermissions      = 0o600
	directoryPermissions = 0o700
)

// rejectedSuffix is appended to the configuration file's name to keep an
// edit that failed validation.
const rejectedSuffix = ".rejected"

// The environment variables naming the user's editor, most specific first.
const (
	envVisual = "VISUAL"
	envEditor = "EDITOR"
)

// newEditCommand returns `unifi config edit`.
func newEditCommand(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "edit",
		Short: "Open the configuration file in your editor",
		Long: "Open the configuration file in your editor and validate it when the\n" +
			"editor exits.\n\n" +
			"The editor is taken from $VISUAL, then $EDITOR, and falls back to vi. An\n" +
			"edit that does not validate is not kept: the previous file is restored,\n" +
			"the error is shown, and the rejected text is saved next to the file with\n" +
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

// runEdit opens the editor on the configuration file and keeps the result
// only when it validates.
func runEdit(cmd *cobra.Command, opts *options) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	path := opts.configFile

	original, existed, readErr := readConfig(path)
	if readErr != nil {
		return readErr
	}

	before := original
	if !existed {
		before = []byte(starter(currentOrDefault(scope.Context(), opts.application)))

		if writeErr := writeConfig(path, before); writeErr != nil {
			return writeErr
		}
	}

	if editErr := opts.editor(scope.Context(), cmd, path); editErr != nil {
		restore(path, original, existed)

		return humane.Wrap(editErr, "The editor did not exit cleanly, so the configuration was left unchanged.",
			"Set $VISUAL or $EDITOR to the editor to use, for example `EDITOR=nano unifi config edit`.",
			"Editors that return immediately need a wait flag, such as `code --wait`.")
	}

	edited, _, rereadErr := readConfig(path)
	if rereadErr != nil {
		return rereadErr
	}

	if bytes.Equal(edited, before) {
		restore(path, original, existed)

		return scope.Done("The configuration was not changed.")
	}

	if _, parseErr := parse(opts.application, edited); parseErr != nil {
		rejected := path + rejectedSuffix
		advice := []string{"Run `unifi config edit` again to retry."}

		if keepErr := os.WriteFile(rejected, edited, filePermissions); keepErr == nil {
			advice = append(advice, fmt.Sprintf("Your rejected edit was kept in %s.", rejected))
		}

		restore(path, original, existed)

		return humane.Wrap(parseErr, "The edited configuration is not valid, so the previous one was restored.", advice...)
	}

	return scope.Done("Saved the configuration to %s.", path)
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

// writeConfig writes the configuration file with owner-only permissions,
// creating its directory.
func writeConfig(path string, data []byte) humane.Error {
	directory := filepath.Dir(path)
	if mkdirErr := os.MkdirAll(directory, directoryPermissions); mkdirErr != nil {
		return humane.Wrap(mkdirErr, fmt.Sprintf("The configuration directory %q could not be created.", directory),
			"Check the permissions of the parent directory.")
	}

	if writeErr := os.WriteFile(path, data, filePermissions); writeErr != nil {
		return humane.Wrap(writeErr, fmt.Sprintf("The configuration file %q could not be written.", path),
			"Check the file's permissions and the free disk space.")
	}

	return nil
}

// restore puts the configuration file back the way it was before an edit.
// It is best effort: the failure being reported is the more useful one.
func restore(path string, original []byte, existed bool) {
	if !existed {
		_ = os.Remove(path)
		return
	}

	_ = os.WriteFile(path, original, filePermissions)
}

// environmentEditor returns the Editor that runs the program named by
// $VISUAL or $EDITOR, attached to the command's streams.
func environmentEditor(application *app.App) Editor {
	return func(ctx context.Context, cmd *cobra.Command, path string) error {
		words := strings.Fields(editorCommand(application))

		//nolint:gosec // G204: running the editor the user configured is the purpose of the command
		process := exec.CommandContext(ctx, words[0], append(words[1:], path)...)
		process.Stdin = cmd.InOrStdin()
		process.Stdout = cmd.OutOrStdout()
		process.Stderr = cmd.ErrOrStderr()

		if runErr := process.Run(); runErr != nil {
			return humane.Wrap(runErr, fmt.Sprintf("The editor `%s` failed.", strings.Join(words, " ")),
				"Check that the editor is installed and on your PATH.")
		}

		return nil
	}
}

// editorCommand returns the user's editor command line.
func editorCommand(application *app.App) string {
	for _, variable := range []string{envVisual, envEditor} {
		if value, set := application.LookupEnv(variable); set && strings.TrimSpace(value) != "" {
			return value
		}
	}

	if runtime.GOOS == "windows" {
		return "notepad"
	}

	return "vi"
}
