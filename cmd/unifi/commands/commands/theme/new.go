package theme

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	tuitheme "github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// The permissions of a theme file and of the themes directory. Themes hold
// no secrets, so they are readable by others, which keeps dotfiles shareable.
const (
	themeFilePermissions = 0o644
	themesDirPermissions = 0o755
)

// themeExtension is the extension of a theme file.
const themeExtension = ".yaml"

// flagExtends names the --extends flag.
const flagExtends = "extends"

// newConfig holds the flags of `unifi theme new`.
type newConfig struct {
	extends string
}

// created is the structured result of `unifi theme new`.
type created struct {
	// Name is the new theme's name.
	Name string `json:"name" yaml:"name"`

	// Path is the theme file that was written.
	Path string `json:"path" yaml:"path"`

	// Extends is the theme the new one inherits from.
	Extends string `json:"extends" yaml:"extends"`
}

// newNewCommand returns `unifi theme new`.
func newNewCommand(opts *options) *cobra.Command {
	cfg := &newConfig{}

	cmd := &cobra.Command{
		Use:     "create <name>",
		Aliases: []string{"new"},
		Short:   "Scaffold a theme file of your own",
		Long: "Scaffold <name>.yaml in the themes directory.\n\n" +
			"The new theme extends an existing one, so it works right away: the file\n" +
			"lists every token with the inherited value as a comment, ready to be\n" +
			"uncommented and changed. It starts with a schema reference, so editors\n" +
			"with a YAML language server complete and validate it.",
		Example: "  unifi theme create homelab\n" +
			"  unifi theme create arctic --extends nord\n" +
			"  unifi theme create homelab && unifi theme edit homelab",
		Args: support.ExactArgs("name"),
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runNew(cmd, opts, cfg, args[0])
		},
	}

	cmd.Flags().StringVar(&cfg.extends, flagExtends, tuitheme.DefaultName, "theme the new one inherits from")
	_ = cmd.RegisterFlagCompletionFunc(flagExtends, completion.Themes(opts.application))

	return cmd
}

// runNew writes the scaffold of a new theme.
func runNew(cmd *cobra.Command, opts *options, cfg *newConfig, name string) error {
	scope, scopeErr := support.Begin(cmd, opts.application)
	if scopeErr != nil {
		return scopeErr
	}

	if nameErr := checkName(name); nameErr != nil {
		return nameErr
	}

	if name == cfg.extends {
		return humane.New(fmt.Sprintf("The theme %q cannot extend itself.", name),
			"Choose another name, or another theme for `--extends`.")
	}

	base, baseErr := opts.application.ThemeCatalog().Definition(cfg.extends)
	if baseErr != nil {
		return humane.Wrap(baseErr, fmt.Sprintf("The theme %q to extend could not be loaded.", cfg.extends),
			"Pass one of the themes listed by `unifi theme get` to `--extends`.")
	}

	path := filepath.Join(opts.themesDir, name+themeExtension)

	if writeErr := writeTheme(path, scaffold(name, cfg.extends, base)); writeErr != nil {
		return writeErr
	}

	result := created{Name: name, Path: path, Extends: cfg.extends}

	return scope.Success(result, fmt.Sprintf("Created the theme %q in %s.", name, path),
		"Edit the file: every token is listed with the value it inherits.",
		fmt.Sprintf("See it with `unifi theme preview %s`.", name),
		fmt.Sprintf("Select it with `unifi theme use %s`.", name))
}

// checkName validates a theme name: it becomes a file name and a value typed
// on the command line.
func checkName(name string) humane.Error {
	valid := name != "" && !strings.HasPrefix(name, "-")

	for _, char := range name {
		isLetter := char >= 'a' && char <= 'z'
		isDigit := char >= '0' && char <= '9'

		if !isLetter && !isDigit && char != '-' && char != '_' {
			valid = false
		}
	}

	if valid {
		return nil
	}

	return humane.New(fmt.Sprintf("%q is not a valid theme name.", name),
		"Use lower-case letters, digits, `-` and `_`, for example `homelab` or `my-nord`.")
}

// writeTheme writes a new theme file, refusing to replace an existing one.
func writeTheme(path string, content string) humane.Error {
	directory := filepath.Dir(path)

	//nolint:gosec // G301: themes hold no secrets, and a readable directory keeps dotfiles shareable
	if mkdirErr := os.MkdirAll(directory, themesDirPermissions); mkdirErr != nil {
		return humane.Wrap(mkdirErr, fmt.Sprintf("The themes directory %q could not be created.", directory),
			"Check the permissions of the parent directory.")
	}

	//nolint:gosec // G302,G304: themes hold no secrets; the path is built from the validated theme name
	file, openErr := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, themeFilePermissions)
	if errors.Is(openErr, fs.ErrExist) {
		return humane.New(fmt.Sprintf("The theme file %s already exists.", path),
			"Choose another name, or edit the existing file.",
			"Delete the file first to scaffold it again.")
	}

	if openErr != nil {
		return humane.Wrap(openErr, fmt.Sprintf("The theme file %q could not be created.", path),
			"Check the permissions of the themes directory.")
	}

	_, writeErr := file.WriteString(content)
	closeErr := file.Close()

	if writeErr != nil || closeErr != nil {
		return humane.Wrap(errors.Join(writeErr, closeErr), fmt.Sprintf("The theme file %q could not be written.", path),
			"Check the free disk space.")
	}

	return nil
}
