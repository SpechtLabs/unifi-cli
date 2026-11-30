// Package clitest runs the real unifi command tree against an in-process
// mock controller. The golden tests and the command tests share it, so every
// test exercises the same path a user does: cobra, the wiring, the HTTP
// client and the controller API.
package clitest

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/spf13/cobra"

	"github.com/spechtlabs/unifi-cli/cmd/unifi/commands"
	"github.com/spechtlabs/unifi-cli/cmd/unifi/internal/support"
	"github.com/spechtlabs/unifi-cli/internal/app"
	"github.com/spechtlabs/unifi-cli/pkg/config"
	configmocks "github.com/spechtlabs/unifi-cli/pkg/config/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/credential"
	credentialmocks "github.com/spechtlabs/unifi-cli/pkg/credential/mocks"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller"
	"github.com/spechtlabs/unifi-cli/pkg/mockcontroller/cloud"
)

// The names of the contexts every Env starts with.
const (
	// ContextHome is the current context: a local account on the mock
	// controller, site "Default".
	ContextHome = "home"

	// ContextLake targets the second site of the same controller.
	ContextLake = "lake"

	// ContextCloud reaches the controller through the mock cloud connector.
	ContextCloud = "cloud"

	// cloudPrefix is where the mock cloud is mounted on the test server.
	cloudPrefix = "/cloud"
)

// Env is one isolated installation of unifi-cli talking to its own mock
// controller.
type Env struct {
	// Controller is the mock controller behind the server.
	Controller *mockcontroller.Server

	// URL is the base URL of the test server.
	URL string

	// Config is the in-memory configuration store.
	Config *configmocks.Store

	// Credentials is the in-memory secret store.
	Credentials *credentialmocks.Store

	// Environment holds the environment variables commands see.
	Environment map[string]string

	// Themes holds the user's theme files.
	Themes fstest.MapFS

	// ThemesDir, when set, is a real directory that replaces Themes: the
	// theme commands that write files (create, edit, delete) need one.
	ThemesDir string

	// Stdin is what commands read from standard input.
	Stdin string

	// Build is the build information commands report.
	Build app.Build
}

// Result is the outcome of one command run.
type Result struct {
	// Stdout is what the command wrote to standard output.
	Stdout string

	// Stderr is what the command wrote to standard error, including a
	// rendered error.
	Stderr string

	// Code is the process exit code.
	Code int
}

// New starts a mock controller with the deterministic demo data set and
// returns an environment configured with three contexts for it.
func New(t *testing.T) *Env {
	t.Helper()

	controller := mockcontroller.New(mockcontroller.WithDeterministic())
	cloudServer := cloud.New(controller, cloud.WithClock(mockcontroller.DemoTime))

	mux := http.NewServeMux()
	mux.Handle(cloudPrefix+"/", http.StripPrefix(cloudPrefix, cloudServer))
	mux.Handle("/", controller)

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	file := config.Default()
	file.CurrentContext = ContextHome
	file.SetAccount(config.Account{Name: "local", Type: config.AccountLocal})
	file.SetAccount(config.Account{Name: "demo", Type: config.AccountCloud, Email: cloud.DemoUsername})
	file.SetController(config.Controller{Name: "udm", Address: server.URL})
	file.SetController(config.Controller{Name: "udm-cloud", ConsoleID: cloud.ConsoleHomeID, CloudAddress: server.URL + cloudPrefix})
	file.SetContext(config.Context{Name: ContextHome, Account: "local", Controller: "udm", Site: "Default"})
	file.SetContext(config.Context{Name: ContextLake, Account: "local", Controller: "udm", Site: "Lake House"})
	file.SetContext(config.Context{Name: ContextCloud, Account: "demo", Controller: "udm-cloud", Site: "Default"})

	credentials := credentialmocks.NewStore("memory")
	credentials.Seed("local", credential.Secret{APIKey: mockcontroller.DefaultAPIKey})
	credentials.Seed("demo", credential.Secret{APIKey: cloud.DefaultAPIKey})

	return &Env{
		Controller:  controller,
		URL:         server.URL,
		Config:      configmocks.NewStore(file),
		Credentials: credentials,
		Environment: map[string]string{},
		Themes:      fstest.MapFS{},
		Build:       app.Build{Version: "0.0.0-test", Commit: "abcdef0", Date: "2026-01-01T00:00:00Z"},
	}
}

// App wires an application on the environment's fakes.
func (env *Env) App() *app.App {
	environ := make([]string, 0, len(env.Environment))
	for key, value := range env.Environment {
		environ = append(environ, key+"="+value)
	}

	paths := config.Paths{
		ConfigDir: "/config", ConfigFile: "/config/config.yaml", ThemesDir: "/config/themes",
		CredentialsFile: "/config/credentials.yaml", StateDir: "/state", LogFile: "/state/unifi.log",
		HistoryFile: "/state/history",
	}

	var themes fs.FS = env.Themes

	if env.ThemesDir != "" {
		paths.ThemesDir = env.ThemesDir
		themes = os.DirFS(env.ThemesDir)
	}

	return app.New(
		app.WithBuild(env.Build),
		app.WithEnvironment(func(key string) (string, bool) {
			value, set := env.Environment[key]
			return value, set
		}),
		app.WithEnviron(environ),
		app.WithPaths(paths),
		app.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))),
		app.WithClock(mockcontroller.DemoTime),
		app.WithConfigStore(env.Config),
		app.WithCredentials(env.Credentials),
		app.WithThemes(themes),
		app.WithDarkBackground(func() bool { return true }),
	)
}

// Run executes `unifi <args>` and returns what it printed and its exit code.
func (env *Env) Run(t *testing.T, args ...string) Result {
	t.Helper()

	return env.RunContext(t.Context(), args...)
}

// RunContext is Run with an explicit context.
func (env *Env) RunContext(ctx context.Context, args ...string) Result {
	application := env.App()
	defer application.Close(context.WithoutCancel(ctx))

	root := commands.NewRoot(commands.WithApp(application))

	return execute(ctx, env, application, root, args)
}

// Build constructs the commands under test from the wired application.
type Build func(application *app.App) []*cobra.Command

// RunCommands executes `unifi <args>` on a minimal root that carries the
// global flags and only the commands build returns. Package tests use it to
// exercise a subject without depending on the full command tree.
func (env *Env) RunCommands(t *testing.T, build Build, args ...string) Result {
	t.Helper()

	ctx := t.Context()

	application := env.App()
	defer application.Close(context.WithoutCancel(ctx))

	root := support.Structural(&cobra.Command{Use: "unifi", SilenceErrors: true, SilenceUsage: true})
	root.AddGroup(support.Groups()...)
	support.AddGlobalFlags(root)
	root.AddCommand(build(application)...)

	return execute(ctx, env, application, root, args)
}

// execute runs a root command and renders its error the way main does.
func execute(ctx context.Context, env *Env, application *app.App, root *cobra.Command, args []string) Result {
	var stdout, stderr bytes.Buffer

	root.SetArgs(args)
	root.SetIn(strings.NewReader(env.Stdin))
	root.SetOut(&stdout)
	root.SetErr(&stderr)

	code := support.ExitOK
	if executeErr := root.ExecuteContext(ctx); executeErr != nil {
		code = support.DisplayError(ctx, &stderr, application, root, executeErr)
	}

	return Result{Stdout: stdout.String(), Stderr: stderr.String(), Code: code}
}

// AddLocalContext adds a context for a controller on the local network: a
// local account holding apiKey, a controller at address, and a context on the
// site "Default", all named name. Tests use it to reach the mock controller
// with another key, or to point a context at an address nothing listens on.
func (env *Env) AddLocalContext(name, address, apiKey string) {
	file := env.Config.File
	file.SetAccount(config.Account{Name: name, Type: config.AccountLocal})
	file.SetController(config.Controller{Name: name, Address: address})
	file.SetContext(config.Context{Name: name, Account: name, Controller: name, Site: "Default"})
	env.Config.File = file

	env.Credentials.Seed(name, credential.Secret{APIKey: apiKey})
}

// AddReadOnlyContext adds a context named name that reaches the mock
// controller with its read-only API key, so every write is refused.
func (env *Env) AddReadOnlyContext(name string) {
	env.AddLocalContext(name, env.URL, mockcontroller.DefaultReadOnlyAPIKey)
}
