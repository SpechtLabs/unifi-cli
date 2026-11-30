package resourcecmd

import (
	"fmt"
	"os/exec"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/internal/app"
)

// fallbackEditor is the editor used when neither VISUAL nor EDITOR is set.
const fallbackEditor = "vi"

// Editor opens the file at path for the user to edit and returns when they
// are done. Tests replace it with a function that rewrites the file.
type Editor func(cmd *cobra.Command, path string) humane.Error

// environmentEditor returns the Editor that runs the program named by
// $VISUAL or $EDITOR, attached to the command's streams.
func environmentEditor(application *app.App) Editor {
	return func(cmd *cobra.Command, path string) humane.Error {
		program := editorProgram(application)

		arguments := append(strings.Fields(program), path)

		process := exec.CommandContext(cmd.Context(), arguments[0], arguments[1:]...) //nolint:gosec // G204: running the user's own $EDITOR is the purpose
		process.Stdin = cmd.InOrStdin()
		process.Stdout = cmd.OutOrStdout()
		process.Stderr = cmd.ErrOrStderr()

		if runErr := process.Run(); runErr != nil {
			return humane.Wrap(runErr, fmt.Sprintf("The editor `%s` did not finish successfully.", program),
				"Set the editor to use with the EDITOR environment variable, for example `EDITOR=nano`.",
				"For editors that return at once, pass their wait flag, for example `EDITOR=\"code --wait\"`.")
		}

		return nil
	}
}

// editorProgram returns the user's editor command line.
func editorProgram(application *app.App) string {
	for _, variable := range []string{"VISUAL", "EDITOR"} {
		if program, set := application.LookupEnv(variable); set && strings.TrimSpace(program) != "" {
			return strings.TrimSpace(program)
		}
	}

	return fallbackEditor
}
