package docs

import (
	"fmt"
	"os"
	"path/filepath"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// flagDir names the flag that selects the output directory.
const flagDir = "dir"

// The permissions of the generated directory and pages. They are public
// documentation that the website build and other users must be able to read.
const (
	dirMode  = 0o755
	fileMode = 0o644
)

// generateConfig holds the flags of `unifi docs generate`.
type generateConfig struct {
	dir string

	application *app.App
}

// Generated is the structured result of `unifi docs generate`.
type Generated struct {
	// Dir is the directory the pages were written to.
	Dir string `json:"dir" yaml:"dir"`

	// Files lists the written pages in order, relative to Dir.
	Files []string `json:"files" yaml:"files"`
}

// newGenerateCommand returns `unifi docs generate`.
func newGenerateCommand(opts *options) *cobra.Command {
	cfg := &generateConfig{application: opts.application}

	cmd := &cobra.Command{
		Use:   "generate --dir <dir>",
		Short: "Generate the Markdown CLI reference",
		Long: "Generate the CLI reference of the documentation website.\n\n" +
			"One Markdown page is written per top-level command, covering the\n" +
			"command and all of its subcommands: synopsis, description, examples,\n" +
			"flags and inherited flags. README.md indexes the pages by help group\n" +
			"and documents the global flags.\n\n" +
			"The output is deterministic: commands and flags are sorted and nothing\n" +
			"depends on the time, the machine or the configuration, so regenerating\n" +
			"without a change to the commands produces no diff. Existing pages are\n" +
			"overwritten; pages of commands that no longer exist are not removed.",
		Example:               "  unifi docs generate --dir docs/reference/cli",
		Args:                  noArgs,
		DisableFlagsInUseLine: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runGenerate(cmd, cfg)
		},
	}

	cmd.Flags().StringVar(&cfg.dir, flagDir, "", "directory to write the pages to; created when missing")
	_ = cmd.MarkFlagDirname(flagDir)

	return cmd
}

// noArgs rejects positional arguments, which can only be a directory given
// without its flag.
func noArgs(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}

	return humane.New(fmt.Sprintf("`%s` takes no arguments.", cmd.CommandPath()),
		fmt.Sprintf("Pass the output directory with `--dir %s`.", args[0]))
}

// runGenerate renders every page of the reference and writes it.
func runGenerate(cmd *cobra.Command, cfg *generateConfig) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return scopeErr
	}

	if cfg.dir == "" {
		return humane.New("No output directory was given.",
			"Pass one with `--dir`, for example `unifi docs generate --dir docs/reference/cli`.")
	}

	rendered := pages(cmd.Root())

	//nolint:gosec // G301: the pages are public documentation that the website build and other users must read
	if mkdirErr := os.MkdirAll(cfg.dir, dirMode); mkdirErr != nil {
		return humane.Wrap(mkdirErr, fmt.Sprintf("The directory %q could not be created.", cfg.dir),
			"Check that the parent directory exists and is writable.",
			"Pass another directory with `--dir`.")
	}

	result := Generated{Dir: cfg.dir, Files: make([]string, 0, len(rendered))}

	for _, rendering := range rendered {
		path := filepath.Join(cfg.dir, rendering.file)

		//nolint:gosec // G306: the pages are public documentation that the website build and other users must read
		if writeErr := os.WriteFile(path, []byte(rendering.content), fileMode); writeErr != nil {
			return humane.Wrap(writeErr, fmt.Sprintf("The page %q could not be written.", path),
				"Check that the directory is writable and the disk is not full.")
		}

		result.Files = append(result.Files, rendering.file)
	}

	return scope.Success(result, fmt.Sprintf("Wrote %d pages of CLI reference to %s.", len(result.Files), cfg.dir))
}
