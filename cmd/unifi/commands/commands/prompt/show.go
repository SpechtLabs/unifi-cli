package prompt

import (
	"fmt"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/completion"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	"github.com/spechtlabs/unifi-cli/pkg/output"
	promptsegment "github.com/spechtlabs/unifi-cli/pkg/prompt"
)

// showLong is the description shared by `unifi prompt` and
// `unifi prompt show`.
const showLong = "Print the prompt segment of the current context.\n\n" +
	"The segment is built from the configuration file alone: no network call,\n" +
	"no keychain access. It is safe to run on every prompt. When no context is\n" +
	"selected it prints nothing and exits 0, so a prompt simply stays empty.\n\n" +
	"The format is a template with the placeholders {context}, {site},\n" +
	"{controller} and {account}. Without --format the command uses\n" +
	"`preferences.prompt.format` from the configuration, which defaults to\n" +
	"`{context}`. Separators left dangling by an empty value are trimmed.\n\n" +
	"With --check nothing is printed: the exit code is 0 when a context is\n" +
	"selected and 1 otherwise, which is what a prompt's `when` condition needs."

// showConfig holds the flags of `unifi prompt [show]`.
type showConfig struct {
	format string
	check  bool

	application *app.App
}

// Segment is the structured form of the prompt segment.
type Segment struct {
	// Context is the name of the selected context.
	Context string `json:"context" yaml:"context"`

	// Site is the context's default site.
	Site string `json:"site" yaml:"site"`

	// Controller is the name of the context's controller.
	Controller string `json:"controller" yaml:"controller"`

	// Account is the name of the context's account.
	Account string `json:"account" yaml:"account"`

	// Segment is the rendered prompt segment.
	Segment string `json:"segment" yaml:"segment"`
}

// newShowCommand returns `unifi prompt show`.
func newShowCommand(opts *options) *cobra.Command {
	cfg := &showConfig{application: opts.application}

	cmd := &cobra.Command{
		Use:   "show",
		Short: "Print the prompt segment of the current context",
		Long:  showLong,
		Example: "  unifi prompt show\n" +
			"  unifi prompt show --format '{context} · {site}'\n" +
			"  unifi prompt show --context lake\n" +
			"  unifi prompt show --check\n" +
			"  unifi prompt show --output json",
		Args:              noArgs,
		ValidArgsFunction: completion.None,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runShow(cmd, cfg)
		},
	}

	addShowFlags(cmd, cfg)

	return cmd
}

// noArgs rejects positional arguments of `unifi prompt show`.
func noArgs(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}

	return humane.New(fmt.Sprintf("`%s` takes no arguments.", cmd.CommandPath()),
		"Select another context with `--context <name>`.",
		"Change the segment with `--format '{context} · {site}'`.")
}

// addShowFlags declares the flags `unifi prompt` and `unifi prompt show`
// share.
func addShowFlags(cmd *cobra.Command, cfg *showConfig) {
	flags := cmd.Flags()
	flags.StringVar(&cfg.format, "format", "", "segment template, such as '{context} · {site}'")
	flags.BoolVar(&cfg.check, "check", false, "print nothing; exit 0 when a context is selected, 1 otherwise")

	_ = cmd.RegisterFlagCompletionFunc("format", completion.Fixed(
		"{context}\tthe context name",
		"{context} · {site}\tcontext and site",
		"{context}@{controller}\tcontext and controller",
		"{account}@{controller}/{site}\taccount, controller and site",
	))
}

// runShow prints the segment of the selected context. Every way of not
// having a context, a broken configuration included, leaves the prompt
// empty instead of printing an error into it.
func runShow(cmd *cobra.Command, cfg *showConfig) error {
	// A format typed on the command line is checked, because a typo there
	// is a mistake to point out. The configured format is not: the prompt
	// must never print an error into every new line of a shell.
	if formatErr := checkFormat(cfg.format); formatErr != nil {
		return formatErr
	}

	file, loadErr := cfg.application.Config(cmd.Context())
	if loadErr != nil {
		cfg.application.Logger().Warn("prompt: the configuration could not be loaded", "error", loadErr.Error())

		return cfg.nothing()
	}

	resolved, selected := selectedContext(cmd, file)
	if !selected {
		return cfg.nothing()
	}

	if cfg.check {
		return nil
	}

	format := cfg.format
	if format == "" {
		format = file.Preferences.Prompt.Format
	}

	segment := promptsegment.Segment(format, resolved)

	return write(cmd, Segment{
		Context:    resolved.Context.Name,
		Site:       resolved.Context.Site,
		Controller: resolved.Controller.Name,
		Account:    resolved.Account.Name,
		Segment:    segment,
	})
}

// nothing is the outcome when no context is selected: silence, and a failing
// exit code only when the caller asked with --check.
func (cfg *showConfig) nothing() error {
	if cfg.check {
		return support.ExitCodeError{Code: support.ExitError}
	}

	return nil
}

// selectedContext finds the context --context or the configuration selects.
// A context whose account or controller entry is missing still has a segment:
// the names the context refers to stand in for the entries.
func selectedContext(cmd *cobra.Command, file config.File) (config.Resolved, bool) {
	name, _ := cmd.Flags().GetString(support.FlagContext)
	if name == "" {
		name = file.CurrentContext
	}

	selected, found := file.Context(name)
	if !found {
		return config.Resolved{}, false
	}

	if site, _ := cmd.Flags().GetString(support.FlagSite); site != "" {
		selected.Site = site
	}

	resolved := config.Resolved{Context: selected}

	if account, accountFound := file.Account(selected.Account); accountFound {
		resolved.Account = account
	} else {
		resolved.Account = config.Account{Name: selected.Account}
	}

	if controller, controllerFound := file.Controller(selected.Controller); controllerFound {
		resolved.Controller = controller
	} else {
		resolved.Controller = config.Controller{Name: selected.Controller}
	}

	return resolved, true
}

// write prints the segment: bare text by default, the structured form with
// --output json or yaml. It reads only the flag, not the configured default
// format, because a prompt always wants the bare text.
func write(cmd *cobra.Command, segment Segment) humane.Error {
	formatName, _ := cmd.Flags().GetString(support.FlagOutput)

	format, formatErr := output.ParseFormat(formatName)
	if formatErr != nil {
		return formatErr
	}

	switch format {
	case output.JSON:
		return output.WriteJSON(cmd.OutOrStdout(), segment)
	case output.YAML:
		return output.WriteYAML(cmd.OutOrStdout(), segment)
	case output.Text, output.Wide:
	}

	if segment.Segment == "" {
		return nil
	}

	if _, writeErr := fmt.Fprintln(cmd.OutOrStdout(), segment.Segment); writeErr != nil {
		return humane.Wrap(writeErr, "The prompt segment could not be written.",
			"Check that the terminal or the pipe the command writes to is still open.")
	}

	return nil
}

// placeholders are the placeholders a segment format may use.
func placeholders() []string {
	return []string{"{context}", "{site}", "{controller}", "{account}"}
}

// checkFormat rejects a format with a placeholder the segment does not
// know, as in "{contxt}", which would otherwise be printed as it is.
func checkFormat(format string) humane.Error {
	rest := format

	for {
		start := strings.Index(rest, "{")
		if start < 0 {
			return nil
		}

		end := strings.Index(rest[start:], "}")
		if end < 0 {
			return nil
		}

		placeholder := rest[start : start+end+1]
		if !slices.Contains(placeholders(), placeholder) {
			return humane.New(fmt.Sprintf("%q is not a placeholder of the prompt segment.", placeholder),
				fmt.Sprintf("Use %s.", strings.Join(placeholders(), ", ")),
				"For example `unifi prompt --format '{context} · {site}'`.")
		}

		rest = rest[start+end+1:]
	}
}
