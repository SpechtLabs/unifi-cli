package support

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"

	"github.com/charmbracelet/colorprofile"
	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/client/transport"
	"github.com/spechtlabs/unifi-cli/pkg/tui/component/notice"
	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// The process exit codes.
const (
	// ExitOK means the command succeeded.
	ExitOK = 0

	// ExitError means the command failed.
	ExitError = 1

	// ExitChanges means `unifi diff` found differences.
	ExitChanges = 2

	// ExitCanceled means the command was interrupted.
	ExitCanceled = 130
)

// The widths error messages wrap at.
const (
	// errorWidth is used when the terminal's width is unknown.
	errorWidth = 100

	// minErrorWidth keeps advice readable on a narrow terminal: below it
	// the lines wrap in the terminal instead.
	minErrorWidth = 60

	// maxErrorWidth keeps the lines short enough to read on a wide one.
	maxErrorWidth = 120
)

// ExitCodeError is returned by commands that succeeded in doing their job but
// must exit with a specific code, such as `unifi diff` finding changes. It is
// not displayed.
type ExitCodeError struct {
	// Code is the process exit code.
	Code int
}

// Error implements error.
func (exitErr ExitCodeError) Error() string {
	return fmt.Sprintf("exit code %d", exitErr.Code)
}

// logHint is how advice points at the application log. Layers below the
// command boundary add such a line of their own; DisplayError shows it once.
const logHint = "Details are in the log"

// DisplayError renders a command's error once and returns the process exit
// code. The user sees the most specific failure as the headline, what the
// command was doing when it differs, advice, and at most one technical
// line; the whole chain of causes, with request paths and status codes,
// goes to the application log, which is pointed at only for failures that
// are worth looking into there.
//
// root is the command that was executed. Its --theme and --color-scheme
// flags style the error like they style every other output; a theme that
// cannot be loaded falls back to the default one, since the error at hand
// matters more than the one about its styling. A nil root uses the
// configured theme.
func DisplayError(ctx context.Context, writer io.Writer, application *app.App, root *cobra.Command, err error) int {
	if exitErr, isExit := errors.AsType[ExitCodeError](err); isExit {
		return exitErr.Code
	}

	explained := Describe(err)
	application.Logger().Error("command failed", failureAttributes(explained, err)...)

	// A controller that no longer presents its pinned certificate is not
	// explained like any untrusted one, see PinMismatch. The log keeps the
	// original failure.
	if mismatch := pinMismatch(ctx, application, root, err); mismatch != nil {
		explained = Describe(mismatch)
	}

	// A controller that no longer accepts the key or no longer knows what
	// was asked for may have changed under the cache: the next command
	// starts from fresh answers.
	if transport.IsStatus(err, http.StatusUnauthorized) || transport.IsNotFound(err) {
		application.InvalidateCache(context.WithoutCancel(ctx))
	}

	if errors.Is(err, context.Canceled) {
		return ExitCanceled
	}

	advice := explained.Advice
	if explained.Unexpected {
		advice = append(advice, fmt.Sprintf("%s: %s", logHint, application.Paths().LogFile))
	}

	options := []notice.Option{
		notice.WithKind(notice.KindError),
		notice.WithMessage(explained.Message),
		notice.WithAdvice(advice...),
	}

	if explained.Context != "" {
		options = append(options, notice.WithDetails(explained.Context))
	}

	if explained.Cause != "" {
		options = append(options, notice.WithCauses(explained.Cause))
	}

	rendered := notice.New(errorTheme(ctx, application, root, isTerminalWriter(writer)), options...).
		Render(ErrorWidth(writer, application))

	_, _ = fmt.Fprintln(colorprofile.NewWriter(writer, application.Environ()), rendered)

	return ExitError
}

// failureAttributes are the fields of the log record of a failed command:
// what was shown, the whole chain of causes, and for a request the
// controller answered with an error, the request and the answer.
func failureAttributes(explained Explanation, err error) []any {
	attributes := []any{"error", explained.Message, "while", explained.Context, "causes", explained.Chain}

	if status, isStatus := errors.AsType[*transport.StatusError](err); isStatus {
		attributes = append(attributes,
			"method", status.Method, "path", status.Path, "status", status.StatusCode, "controllerMessage", status.Message)
	}

	return attributes
}

// pinMismatch checks a failure against the controller of the context the
// command selected.
func pinMismatch(ctx context.Context, application *app.App, root *cobra.Command, err error) humane.Error {
	selection := app.Selection{}
	if root != nil {
		selection.Context, _ = root.PersistentFlags().GetString(FlagContext)
	}

	resolved, resolveErr := application.Resolve(context.WithoutCancel(ctx), selection)
	if resolveErr != nil {
		return nil
	}

	return PinMismatch(PinDirectory(application), resolved.Controller, err)
}

// ErrorWidth returns the width an error wraps at on a writer: the width of
// the terminal behind it, kept between 60 and 120 columns, or 100 when the
// writer is not a terminal and COLUMNS does not say.
func ErrorWidth(writer io.Writer, application *app.App) int {
	width, _ := terminalSize(writer, application)
	if width <= 0 {
		return errorWidth
	}

	return min(max(width, minErrorWidth), maxErrorWidth)
}

// errorTheme resolves the theme an error is rendered with from the global
// flags of the executed command. Application.Theme always returns a usable
// theme, so a failure to load the selected one is ignored here.
func errorTheme(ctx context.Context, application *app.App, root *cobra.Command, terminal bool) theme.Theme {
	selection := app.ThemeSelection{Terminal: terminal}

	if root != nil {
		flags := root.PersistentFlags()
		selection.Name, _ = flags.GetString(FlagTheme)
		selection.Scheme, _ = flags.GetString(FlagColorScheme)
	}

	resolved, _ := application.Theme(ctx, selection)

	return resolved
}

// adviceKey reduces an advice line to what it says: its letters and digits
// in lower case, with single spaces between the words.
func adviceKey(line string) string {
	words := strings.FieldsFunc(strings.ToLower(line), func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char)
	})

	return strings.Join(words, " ")
}
