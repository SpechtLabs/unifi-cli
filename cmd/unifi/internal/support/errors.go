package support

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/charmbracelet/colorprofile"
	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/internal/app"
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

// errorWidth is the width error messages wrap at when the terminal's width
// is unknown.
const errorWidth = 100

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

// DisplayError renders a command's error once, with its advice and causes,
// records it in the application log, and returns the process exit code.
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

	message, advice, causes := Explain(err)
	application.Logger().Error("command failed", "error", message, "causes", causes)

	if errors.Is(err, context.Canceled) {
		return ExitCanceled
	}

	// Usage mistakes need no log; failures with an underlying cause do.
	if len(causes) > 0 {
		advice = append(advice, fmt.Sprintf("Details are in the log: %s", application.Paths().LogFile))
	}

	rendered := notice.Error(errorTheme(ctx, application, root), message, advice, causes).Render(errorWidth)

	_, _ = fmt.Fprintln(colorprofile.NewWriter(writer, application.Environ()), rendered)

	return ExitError
}

// errorTheme resolves the theme an error is rendered with from the global
// flags of the executed command. Application.Theme always returns a usable
// theme, so a failure to load the selected one is ignored here.
func errorTheme(ctx context.Context, application *app.App, root *cobra.Command) theme.Theme {
	selection := app.ThemeSelection{}

	if root != nil {
		flags := root.PersistentFlags()
		selection.Name, _ = flags.GetString(FlagTheme)
		selection.Scheme, _ = flags.GetString(FlagColorScheme)
	}

	resolved, _ := application.Theme(ctx, selection)

	return resolved
}

// maxAdvice caps how many advice lines an error shows. A wrapped error
// collects advice at every layer; more than a handful reads as noise.
const maxAdvice = 4

// Explain splits an error into its message, its advice and the chain of
// causes behind it. Errors that are not humane come from cobra's own
// validation; they are rewritten into full sentences with advice (see
// usage.go), so that nothing is ever printed as a lowercase fragment or
// without a next step.
//
// The advice is that of the outermost error, which knows what the user was
// doing, followed by that of the innermost humane cause, which knows what
// actually went wrong. The layers in between mostly rephrase one of the two
// and are left out. Lines that say the same are shown once, and the list is
// capped at maxAdvice lines.
func Explain(err error) (message string, advice []string, causes []string) {
	humaneErr, isHumane := errors.AsType[humane.Error](err)
	if !isHumane {
		message, advice = explainUsage(err.Error())

		return message, advice, nil
	}

	message = humaneErr.Error()

	var innermost humane.Error

	for cause := humaneErr.Cause(); cause != nil; cause = errors.Unwrap(cause) {
		text := cause.Error()
		if len(causes) > 0 && causes[len(causes)-1] == text {
			continue
		}

		causes = append(causes, text)

		if nested, isNested := errors.AsType[humane.Error](cause); isNested {
			innermost = nested
		}
	}

	advice = appendDistinct(nil, humaneErr.Advice())
	if innermost != nil {
		advice = appendDistinct(advice, innermost.Advice())
	}

	if len(advice) > maxAdvice {
		advice = advice[:maxAdvice]
	}

	return message, advice, causes
}

// appendDistinct appends the additions that say something items does not
// say yet. Two lines say the same when they only differ in case, spacing
// and punctuation.
func appendDistinct(items []string, additions []string) []string {
	seen := make(map[string]bool, len(items)+len(additions))
	for _, item := range items {
		seen[adviceKey(item)] = true
	}

	for _, addition := range additions {
		key := adviceKey(addition)
		if key == "" || seen[key] {
			continue
		}

		seen[key] = true

		items = append(items, addition)
	}

	return items
}

// adviceKey reduces an advice line to what it says: its letters and digits
// in lower case, with single spaces between the words.
func adviceKey(line string) string {
	words := strings.FieldsFunc(strings.ToLower(line), func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char)
	})

	return strings.Join(words, " ")
}
