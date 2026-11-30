package support

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"

	humane "github.com/sierrasoftworks/humane-errors-go"
)

// Opener opens a URL in the user's browser.
type Opener func(ctx context.Context, url string) humane.Error

// OpenBrowser opens a URL with the desktop's default handler. It returns as
// soon as the handler was started.
func OpenBrowser(ctx context.Context, url string) humane.Error {
	var command *exec.Cmd

	switch runtime.GOOS {
	case "darwin":
		command = exec.CommandContext(ctx, "open", url) //nolint:gosec // G204: the URL is one argument of a fixed program, no shell is involved
	case "windows":
		command = exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", url) //nolint:gosec // G204: the URL is one argument of a fixed program, no shell is involved
	default:
		command = exec.CommandContext(ctx, "xdg-open", url) //nolint:gosec // G204: the URL is one argument of a fixed program, no shell is involved
	}

	if startErr := command.Start(); startErr != nil {
		return humane.Wrap(startErr, "The browser could not be opened.",
			fmt.Sprintf("Open %s yourself.", url))
	}

	// The handler hands the URL to the browser and exits on its own; its
	// outcome does not matter, so it is released instead of waited for.
	_ = command.Process.Release()

	return nil
}
