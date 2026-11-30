// Command unifi controls a UniFi network from the terminal.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
)

// Build metadata, set by the linker at release time.
var (
	// Version is the release version.
	Version = "dev"

	// Commit is the git commit the binary was built from.
	Commit = "none"

	// Date is the build date.
	Date = "unknown"
)

func main() {
	os.Exit(run())
}

// run executes the command line and returns the process exit code.
func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	application := app.New(
		app.WithBuild(app.Build{Version: Version, Commit: Commit, Date: Date}),
		app.WithEnvironment(os.LookupEnv),
		app.WithEnviron(os.Environ()),
	)
	defer application.Close(context.WithoutCancel(ctx))

	root := commands.NewRoot(commands.WithApp(application))
	root.SetArgs(os.Args[1:])
	root.SetIn(os.Stdin)
	root.SetOut(os.Stdout)
	root.SetErr(os.Stderr)

	executeErr := root.ExecuteContext(ctx)
	if executeErr == nil {
		return support.ExitOK
	}

	return support.DisplayError(ctx, os.Stderr, application, root, executeErr)
}
