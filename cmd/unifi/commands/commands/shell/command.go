// Package shell implements `unifi shell`, an interactive configuration
// shell in the style of a network operating system: modes, abbreviated
// commands, "?" help and tab completion. With --command or with commands on
// standard input it runs them as a script instead.
package shell

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	tea "charm.land/bubbletea/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/output"
	engine "github.com/spechtlabs/unifi-cli/pkg/shell"
	"github.com/spechtlabs/unifi-cli/pkg/shell/backend"
	view "github.com/spechtlabs/unifi-cli/pkg/tui/views/shell"
)

// The names of the command's flags.
const (
	flagCommand  = "command"
	flagNoBanner = "no-banner"
)

// NewCommand returns the `unifi shell` command.
func NewCommand(options ...Option) *cobra.Command {
	cfg := newConfig(options...)

	cmd := &cobra.Command{
		Use:     "shell",
		Aliases: []string{"sh", "console"},
		Short:   "Open an interactive configuration shell",
		Long: "Open an interactive shell on the controller, in the style of a network operating system.\n\n" +
			"The shell starts in exec mode (`show`, `reload`, `block` ...). `configure terminal` enters\n" +
			"configuration mode, from where `interface <device> <port>`, `network <name>`, `wifi <name>`\n" +
			"and others enter the mode of one object. Every keyword can be abbreviated, `?` lists what\n" +
			"can follow at any point, and tab completes keywords and names.\n\n" +
			"With --command, or with commands on standard input, the shell runs them as a script and\n" +
			"stops at the first line that fails. Port commands apply at once; changes to a network,\n" +
			"a WiFi network or another object are staged and need a `commit` line, and a script that\n" +
			"ends without it fails. Commands that would cut something off need `--yes`.\n\n" +
			"The shell prints text. For JSON, end a `show` command that lists objects with `| json`;\n" +
			"`--output json` and `--output yaml` are not accepted.",
		GroupID: support.GroupCLI,
		Args:    cobra.NoArgs,
		Example: "  unifi shell\n" +
			"  unifi shell -c \"show interfaces 'Core Switch'\"\n" +
			"  unifi shell -c \"conf t\" -c \"interface 'Core Switch' NAS\" -c \"poe off\"\n" +
			"  printf 'conf t\\nnetwork IoT\\nvlan 30\\ncommit\\n' | unifi shell",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, cfg)
		},
	}

	cmd.Flags().StringArrayP(flagCommand, "c", nil, "run this command and exit; repeat to run several in order")
	cmd.Flags().Bool(flagNoBanner, false, "do not print the welcome banner")
	support.AddYesFlag(cmd)

	return cmd
}

// invocation is one run of the command: its scope, the connected session
// and the shell's backend on it.
type invocation struct {
	scope      *support.Scope
	session    app.Session
	controller *backend.Backend
}

// run connects the session and starts the shell as a script or as the
// interactive program.
func run(cmd *cobra.Command, cfg *config) error {
	scope, scopeErr := support.Begin(cmd, cfg.application)
	if scopeErr != nil {
		return humane.Wrap(scopeErr, "The shell could not start with these options.",
			"Run `unifi shell --help` to check the flags.")
	}

	if formatErr := checkFormat(cmd, scope.Format); formatErr != nil {
		return formatErr
	}

	session, sessionErr := scope.Session()
	if sessionErr != nil {
		return humane.Wrap(sessionErr, "The shell could not connect to the controller.",
			"Inspect the context with `unifi ctx describe`.")
	}

	current := invocation{
		scope:   scope,
		session: session,
		controller: backend.New(session.Client, session.Site,
			backend.WithContextName(session.Resolved.Context.Name),
			backend.WithRegistry(cfg.application.Registry()),
		),
	}

	commands, _ := cmd.Flags().GetStringArray(flagCommand)
	assumeYes, _ := cmd.Flags().GetBool(support.FlagYes)

	switch {
	case len(commands) > 0:
		return current.script(strings.NewReader(strings.Join(commands, "\n")),
			engine.ScriptOptions{AssumeYes: assumeYes, Source: "--command"})
	case !scope.Interactive:
		return current.script(cmd.InOrStdin(),
			engine.ScriptOptions{AssumeYes: assumeYes, Source: "standard input"})
	}

	return current.interactive()
}

// checkFormat rejects an `--output` format the shell cannot honor: what a
// shell command prints is chosen per command, with an output filter. A
// format that only comes from the preferences is not an error; the shell
// prints text then, as it would without the preference.
func checkFormat(cmd *cobra.Command, format output.Format) humane.Error {
	if !cmd.Flags().Changed(support.FlagOutput) || !format.Structured() {
		return nil
	}

	return humane.New(
		fmt.Sprintf("The shell cannot print everything as %s: `--output %s` does not apply to it.", strings.ToUpper(string(format)), format),
		"End a `show` command that lists objects with the `| json` filter, for example `unifi shell -c \"show clients | json\"`.",
		"Or drop `--output`; the shell accepts `text` and `wide`.",
		fmt.Sprintf("Outside the shell, commands such as `unifi clients get --output %s` print %s directly.", format, strings.ToUpper(string(format))),
	)
}

// engineOptions returns the options every shell of the invocation shares.
func (current invocation) engineOptions() []engine.Option {
	return []engine.Option{
		engine.WithRenderer(view.NewRenderer(current.scope.Theme)),
		engine.WithClock(current.scope.App.Now),
		engine.WithVersion(current.scope.App.Build().Version),
		engine.WithWidth(current.scope.Width),
	}
}

// script runs commands non-interactively and stops at the first failure.
func (current invocation) script(reader io.Reader, options engine.ScriptOptions) error {
	shell := engine.New(current.controller, current.engineOptions()...)

	// RunScript already names the failing line and carries its advice, so
	// its error is the command's error. A nil humane.Error is a nil error.
	return shell.RunScript(current.scope.Context(), reader, current.scope.Out(), options)
}

// interactive runs the inline terminal program until the user leaves.
func (current invocation) interactive() error {
	scope := current.scope
	logger := scope.App.Logger()

	history := engine.NewHistory(engine.WithHistoryFile(scope.App.Paths().HistoryFile))
	if loadErr := history.Load(); loadErr != nil {
		logger.Warn("shell history could not be loaded", "error", loadErr.Error())
	}

	shell := engine.New(current.controller, append(current.engineOptions(), engine.WithHistory(history))...)

	modelOptions := []view.Option{
		view.WithContextFactory(func() (context.Context, context.CancelFunc) {
			return context.WithCancel(scope.Context())
		}),
		view.WithErrorReporter(func(err error) {
			logger.Warn("shell background task failed", "error", err.Error())
		}),
	}

	if noBanner, _ := scope.Cmd.Flags().GetBool(flagNoBanner); !noBanner {
		modelOptions = append(modelOptions, view.WithBanner(current.banner()))
	}

	program := tea.NewProgram(view.NewModel(shell, scope.Theme, modelOptions...),
		tea.WithContext(scope.Context()),
		tea.WithInput(scope.Cmd.InOrStdin()),
		tea.WithOutput(scope.Cmd.OutOrStdout()),
		tea.WithEnvironment(scope.App.Environ()),
	)

	_, runErr := program.Run()

	return programError(runErr)
}

// programError turns the way the terminal program ended into the command's
// error. Being interrupted or killed, by ctrl+c at the terminal's level, a
// signal such as SIGTERM, or the command's context ending, is a normal way
// to leave a shell, like it is for `unifi dashboard`.
func programError(runErr error) error {
	if runErr == nil || errors.Is(runErr, tea.ErrInterrupted) || errors.Is(runErr, tea.ErrProgramKilled) {
		return nil
	}

	return humane.Wrap(runErr, "The interactive shell stopped unexpectedly.",
		"Run single commands with `unifi shell -c \"<command>\"` instead.",
		"Check that the terminal supports interactive programs.")
}

// banner renders the welcome banner.
func (current invocation) banner() string {
	welcome := view.Welcome{
		Version:    current.scope.App.Build().Version,
		Controller: current.session.Resolved.Controller.Name,
		Site:       current.session.Site.Name,
	}

	// The banner is decoration: without the version it still welcomes.
	if controllerInfo, infoErr := current.scope.App.ControllerInfo(current.scope.Context(), current.session); infoErr == nil {
		welcome.Network = controllerInfo.ApplicationVersion
	}

	return view.Banner(current.scope.Theme, welcome, current.scope.Width)
}
