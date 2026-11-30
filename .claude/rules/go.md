---
description: "Go conventions used by unifi-cli and its custom linter"
paths:
  - "**/*.go"
---

# Go code standards

unifi-cli is linted by a `custom-gcl` binary with the `golint-sl` plugin baked in, built from `.custom-gcl.yml`.
Run `mise run lint`; a plain `golangci-lint` binary cannot load the plugin.

## Toolchain and dependencies

- Use the Go version pinned in `.mise.toml`. Install every tool through mise and run the `mise run <task>` targets; CI runs exactly the same targets.
- Prefer the standard library. Add a dependency only when it removes meaningful implementation or maintenance work.
- Keep `go.mod` and `go.sum` tidy after dependency changes.
- Terminal output uses the Charm stack: `lipgloss` for styling, `bubbletea` for interactive programs, `bubbles` for stock widgets.

## Architecture: bricks, manual, model

Think of Lego.

- `pkg/` holds **all the bricks**: every reusable building block, one package per domain. Roughly 90% of the code lives here, even code that would traditionally sit in `internal/`, so the tool stays extensible.
- `internal/` is the **instruction manual**: it only wires bricks from `pkg/` together (session factory, embedded assets). It defines no new bricks.
- `cmd/` is **building the model**: `cmd/unifi/commands` exposes the wiring as cobra commands, `cmd/unifi/internal` holds helpers shared by commands only, `cmd/unifi/testing` holds the golden and e2e suites.
- `api/` holds the API definitions: resource types, manifest kinds, and the generated JSON schemas.

Dependencies point one way: `cmd/` → `internal/` → `pkg/` → `api/`.
Packages under `pkg/` never import `internal/` or `cmd/`; `depguard` enforces it.

Group packages by domain, not by technical function, and do not be afraid to nest.
Packages that belong to the same functional domain share a parent package even when they share no interface (`pkg/client/unifi`, `pkg/client/sitemanager`, `pkg/tui/component/table`, `pkg/tui/views/dashboard`).

### Interface packages

Interfaces are declared **at definition time**, next to the thing they abstract, not at the consumer.
A domain with a seam uses this layout:

```text
pkg/client/unifi/
  interface.go     the interface and the types it speaks
  unifi/           the real implementation
  unifiotel/       the same interface, wrapped with OpenTelemetry spans
  mocks/           the hand-written mock
```

- `interface.go` owns the contract and its doc comments.
- Every implementation and mock carries `var _ pkg.Interface = (*Impl)(nil)`.
- Decorators (`*otel`) wrap an implementation of the same interface, so callers choose instrumented or bare.
- Constructors of implementations return the concrete type; the wiring in `internal/` assigns it to the interface.

Future UniFi applications (Protect, Access) plug in as sibling packages under `pkg/client/` and sibling subjects under `cmd/unifi/commands/commands/`.

### TUI

- `pkg/tui/theme` — design tokens and color schemes. Built-in themes ship embedded; user themes load from `~/.config/unifi-cli/themes/<name>.yaml`.
- `pkg/tui/component/<name>` — the component library. One package per component, each a pure `Render` over a `theme.Theme`, each with golden tests under `testdata/*.ascii`.
- `pkg/tui/views/<screen>` — a view assembles components into a screen and has its own goldens. A view's private customizations of components live in `views/<screen>/components`.
- Add a reusable piece to the component library instead of styling it inline in a view or a command. Commands never call `lipgloss` directly.

## Error handling

- **Return `humane.Error`** (`github.com/sierrasoftworks/humane-errors-go`, always aliased `humane`) from every exported function that can fail.
- Required standard-library and framework signatures (`RunE`, `io.Writer`, `tea.Model`) may return plain `error`.
- Construct as `humane.New(<problem>, <advice…>)`: the problem is a capitalized full sentence ending in `.`; the advice is one or more imperative sentences telling the user how to diagnose or resolve it. Never return an error without advice.
- **Wrap at every abstraction boundary** with `humane.Wrap` and fresh advice for that layer. Do not use `%w`.
- Model failure modes that callers match on as typed errors in `errors.go`, not as exported `errors.New` sentinels.
- Quote identifiers with `%q`; put shell commands in backticks.
- Name error variables distinctly (`loadErr`, `writeErr`) whenever more than one is in scope.

## Functional options and constructors

- Dependency injection uses functional options: `New(required…, options ...Option) *T`, `type Option func(*options)`, one `With<Noun>` setter per field. No long parameter lists.
- `With*` setters assign exactly one field and never return an error.
- One resolver applies options, fills production defaults, and validates.
- `New*` returns the value, never `(T, error)`; defer construction failures to first use.
- Cobra commands follow the same shape: `NewCommand(options ...Option) *cobra.Command`.

## Context, concurrency, safety

- `ctx context.Context` is always parameter zero on every method that does I/O. Never store it in a struct. In cobra leaves use `cmd.Context()`.
- Bound every network call with a timeout defined as a named constant.
- Goroutines must have an exit condition tied to `ctx.Done()`.
- Library code never panics. Close every resource with `defer` right after the error check.
- **No `init()`. No package-level mutable state.** Package `var`s are immutable tables only.
- Abstract `time.Now()` behind an injected clock wherever output depends on it, so goldens stay deterministic.
- Iterate maps in sorted order wherever order can reach output.
- Secrets never appear in argv, stdout, logs, or generated files. Credentials live in the OS keychain.

## Style

- Modern Go, and **no generics** in project code unless a standard-library helper (`slices`, `maps`) needs them at the call site. No `interface{}`: use `any`.
- Receivers are named after the type, spelled out (`client`, `registry`), never one letter.
- Doc-comment every exported symbol and every exported field of a data contract.
- Model enums as a named string type with typed constants.
- Keyed struct literals only. Guard clauses over nested if/else.
- Every `//nolint` names specific rules and carries a reason.
- `gofmt` + `goimports`, imports in three blocks: stdlib / third-party / `github.com/spechtlabs/unifi-cli/...`. US spelling.

## Logging and output

- User-facing output goes through `pkg/tui` components and the `cmd/unifi/internal/support` helpers to `cmd.OutOrStdout()` / `cmd.ErrOrStderr()`. Never `fmt.Print*` to process streams.
- Diagnostics go to the application log (`log/slog`, a rotating file under the state directory) through an injected `*slog.Logger`. Log requests, retries, and failures there so errors are easy to debug; never log secrets.
- Human-readable and machine-readable output are separate contracts. `--output json|yaml` on stdout contains no decoration, hints, or color.

## Cobra commands

- Follow [the command layout rule](cmd-layout.md). Grammar is `unifi <subject> <verb>`.
- `NewCommand` returns a fresh, independent command every call.
- `main.go` owns the signal context, process streams, build metadata, final error display, and the exit code.
- Set `SilenceErrors` and `SilenceUsage` on the root. Render each error once, with its advice.
- Use `RunE` and return errors. Handlers never call `os.Exit`.
- Set an explicit `Args` validator on every executable leaf.
- Every flag and positional argument that names a resource has a completion function from `cmd/unifi/internal/completion`.
- Persistent flags (`--context`, `--site`, `--output`, `--theme`) live on the root.

## Testing

- **Unit tests are table-driven, xunit style**, with the standard library: `cases := []struct{ name string; … }`, `t.Run(tc.name, …)`.
- **Golden tests** pin rendered output. Components and views keep `testdata/*.ascii`; commands keep goldens under `cmd/unifi/testing/testdata/`. Seed with `-update`. Never run `-update` to make a failing golden pass without checking that the change is intended.
- **End-to-end tests are a Ginkgo suite** in `cmd/unifi/testing`, run against the mock controller (`mise run e2e`).
- **Mocks are hand-written** in the domain's `mocks/` package, one file per interface, with `XFunc` overrides and recorded calls.
- Keep automated tests offline and independent of developer credentials and the home directory.
- Test command behavior by constructing a command, setting its arguments and streams, and executing it. Do not call `RunE` directly.
- The suite must pass `-race -shuffle=on`.

## Verification

- `mise run fmt` — format.
- `mise run lint` — custom golangci-lint with golint-sl.
- `mise run test` — unit and golden tests with the race detector.
- `mise run e2e` — Ginkgo suite against the docker-compose mock controller.
- `mise run check` — everything CI runs.
