package support

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/charmbracelet/colorprofile"
	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/output"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// DefaultWidth is the width full-screen layouts render at when the output is
// not a terminal.
const DefaultWidth = 120

// Scope is the resolved environment of one command invocation.
type Scope struct {
	// Cmd is the running command.
	Cmd *cobra.Command

	// App is the wired application.
	App *app.App

	// Format is the selected output format.
	Format output.Format

	// Theme is the resolved theme.
	Theme theme.Theme

	// Width is the terminal's width, zero when the output is not a
	// terminal (tables then render at their natural width).
	Width int

	// Height is the terminal's height, zero when unknown.
	Height int

	// Interactive reports whether both standard input and standard output
	// are terminals. The COLUMNS and LINES variables do not make a pipe
	// interactive; they only override Width and Height.
	Interactive bool

	out    io.Writer
	errOut io.Writer

	// progress is the scope's progress line, see Progress.
	progressMu sync.Mutex
	progress   *Progress

	// progressOff is set once a full-screen program owns the terminal:
	// from then on no progress line is drawn, see RunProgram.
	progressOff bool
}

// Begin resolves the scope of a command invocation from the global flags and
// the configuration. A theme that fails to load does not fail the command:
// the scope falls back to the default theme and notes the problem in the log.
func Begin(cmd *cobra.Command, application *app.App) (*Scope, humane.Error) {
	ctx := cmd.Context()
	flags := cmd.Flags()

	if noCache, _ := flags.GetBool(FlagNoCache); noCache {
		application.DisableCache()
	}

	formatName, _ := flags.GetString(FlagOutput)
	if formatName == "" {
		formatName = application.Preferences(ctx).Output
	}

	format, formatErr := output.ParseFormat(formatName)
	if formatErr != nil {
		return nil, formatErr
	}

	themeName, _ := flags.GetString(FlagTheme)
	scheme, _ := flags.GetString(FlagColorScheme)

	if scheme != "" && !slices.Contains(ColorSchemes(), scheme) {
		return nil, humane.New(fmt.Sprintf("%q is not a color scheme.", scheme),
			fmt.Sprintf("Pass one of: %s.", strings.Join(ColorSchemes(), ", ")),
			"`auto` follows the background of your terminal.")
	}

	// The terminal's background is only worth finding out for output a
	// person reads on a terminal.
	selection := app.ThemeSelection{
		Name:     themeName,
		Scheme:   scheme,
		Terminal: !format.Structured() && (isTerminalWriter(cmd.OutOrStdout()) || isTerminalWriter(cmd.ErrOrStderr())),
	}

	resolvedTheme, themeErr := application.Theme(ctx, selection)
	if themeErr != nil {
		if themeName != "" {
			return nil, themeErr
		}

		application.Logger().Warn("theme could not be loaded, using the default", "error", themeErr.Error())
	}

	scope := &Scope{
		Cmd:    cmd,
		App:    application,
		Format: format,
		Theme:  resolvedTheme,
		out:    colorprofile.NewWriter(cmd.OutOrStdout(), application.Environ()),
		errOut: colorprofile.NewWriter(cmd.ErrOrStderr(), application.Environ()),
	}

	scope.Width, scope.Height = terminalSize(cmd.OutOrStdout(), application)

	// COLUMNS and LINES only override the size. Whether a person is at the
	// other end is decided by the streams themselves: `unifi dashboard | cat`
	// must not start a full-screen program because COLUMNS happens to be set.
	scope.Interactive = isTerminalWriter(cmd.OutOrStdout()) && isTerminal(cmd.InOrStdin())

	return scope, nil
}

// Context returns the command's context.
func (scope *Scope) Context() context.Context {
	return scope.Cmd.Context()
}

// Out returns the writer for results. Styling is downsampled to what the
// terminal supports and stripped when the output is not a terminal.
func (scope *Scope) Out() io.Writer {
	return scope.out
}

// Err returns the writer for diagnostics, with the same styling rules.
func (scope *Scope) Err() io.Writer {
	return scope.errOut
}

// Selection returns what --context and --site selected.
func (scope *Scope) Selection() app.Selection {
	contextName, _ := scope.Cmd.Flags().GetString(FlagContext)
	siteName, _ := scope.Cmd.Flags().GetString(FlagSite)

	return app.Selection{Context: contextName, Site: siteName}
}

// Session connects the selected context and picks the site.
func (scope *Scope) Session() (app.Session, humane.Error) {
	// Connecting can take a moment on a slow link; the line only appears
	// when it does.
	// A command that already says what it is doing keeps its own line.
	if !scope.working() {
		defer scope.Working("Contacting the controller").Stop()
	}

	return scope.App.Session(scope.Context(), scope.Selection())
}

// WidthOr returns the terminal width, or fallback when the output is not a
// terminal.
func (scope *Scope) WidthOr(fallback int) int {
	if scope.Width > 0 {
		return scope.Width
	}

	return fallback
}

// terminalSize returns the size of the terminal behind a writer. The COLUMNS
// and LINES environment variables override it, which also lets scripts and
// tests fix the layout.
func terminalSize(writer io.Writer, application *app.App) (width, height int) {
	if file, isFile := writer.(*os.File); isFile && term.IsTerminal(int(file.Fd())) {
		if terminalWidth, terminalHeight, sizeErr := term.GetSize(int(file.Fd())); sizeErr == nil {
			width, height = terminalWidth, terminalHeight
		}
	}

	if columns, set := application.LookupEnv("COLUMNS"); set {
		if parsed, parseErr := strconv.Atoi(columns); parseErr == nil && parsed > 0 {
			width = parsed
		}
	}

	if lines, set := application.LookupEnv("LINES"); set {
		if parsed, parseErr := strconv.Atoi(lines); parseErr == nil && parsed > 0 {
			height = parsed
		}
	}

	return width, height
}

// isTerminalWriter reports whether a writer is a terminal.
func isTerminalWriter(writer io.Writer) bool {
	file, isFile := writer.(*os.File)

	return isFile && term.IsTerminal(int(file.Fd()))
}

// OutputIsTerminal reports whether the result stream is a terminal, whatever
// COLUMNS says about its width. Views that pad their lines trim them
// otherwise.
func (scope *Scope) OutputIsTerminal() bool {
	return isTerminalWriter(scope.Cmd.OutOrStdout())
}

// SchemeIsAuto reports whether the color scheme follows the terminal's
// background, because neither --color-scheme nor the preferences fix it. A
// full-screen program may then re-theme itself when the terminal reports
// its background: see ThemeForBackground.
func (scope *Scope) SchemeIsAuto() bool {
	flag, _ := scope.Cmd.Flags().GetString(FlagColorScheme)

	return scope.App.SchemeIsAuto(scope.Context(), flag)
}

// ThemeForBackground returns the scope's theme in the variant for a dark or
// a light background. A bubbletea model that receives a
// tea.BackgroundColorMsg passes its IsDark() here and swaps its theme for
// the result; it should only do so while SchemeIsAuto is true. The theme
// keeps its name and glyphs; only the scheme changes. When the variant
// cannot be loaded the scope's theme is returned unchanged.
func (scope *Scope) ThemeForBackground(dark bool) theme.Theme {
	wanted := string(theme.Light)
	if dark {
		wanted = string(theme.Dark)
	}

	if string(scope.Theme.Scheme) == wanted {
		return scope.Theme
	}

	name, _ := scope.Cmd.Flags().GetString(FlagTheme)

	variant, themeErr := scope.App.Theme(scope.Context(), app.ThemeSelection{Name: name, Scheme: wanted})
	if themeErr != nil {
		return scope.Theme
	}

	return variant
}

// isTerminal reports whether a reader is a terminal.
func isTerminal(reader io.Reader) bool {
	file, isFile := reader.(*os.File)

	return isFile && term.IsTerminal(int(file.Fd()))
}
