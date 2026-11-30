# Contributing to unifi-cli

This document covers the development setup, how the code is organized, and how to add the most common kinds of change.
The binding conventions live in `.claude/rules/`: [Go](.claude/rules/go.md), [command layout](.claude/rules/cmd-layout.md), and [Markdown](.claude/rules/markdown.md).
Read them before a larger change; the linter enforces most of them.

## Development setup

Every tool is pinned in `.mise.toml` and installed with [mise](https://mise.jdx.dev/).
Do not install tools any other way: CI runs the same versions through the same tasks.

```bash
git clone https://github.com/SpechtLabs/unifi-cli.git
cd unifi-cli
mise install
mise run build
./bin/unifi version
```

Docker with the compose plugin is needed for the end-to-end suite and the demo controller, and for nothing else.

Optionally install the Git hooks:

```bash
pre-commit install
```

## Tasks

`mise tasks` lists everything.
These are the ones you need daily:

| Task | What it does |
|---|---|
| `mise run build` | Builds `bin/unifi` and `bin/unifi-mock` |
| `mise run fmt` | Formats Go sources with gofmt and goimports |
| `mise run lint` | Runs golangci-lint with the golint-sl plugin |
| `mise run lint:md` | Lints Markdown |
| `mise run lint:yaml` | Lints YAML |
| `mise run test` | Runs unit and golden tests with the race detector |
| `mise run test:update` | Re-records golden files |
| `mise run e2e` | Runs the Ginkgo suite against the mock controller |
| `mise run schema` | Regenerates the JSON schemas under `api/schema/` |
| `mise run docs:reference` | Regenerates the CLI reference under `docs/reference/cli/` |
| `mise run docs:dev` | Serves the documentation website locally |
| `mise run check` | Runs everything CI runs on a pull request, except the e2e suite |

The linter is a custom binary, `./custom-gcl`, with the golint-sl plugin compiled in.
`mise run lint` builds it on first use, which takes a few minutes; a plain `golangci-lint run` cannot load the plugin.

## Architecture: bricks, manual, model

Think of Lego.

- `pkg/` holds the bricks: every reusable building block, one package per domain. Most of the code lives here, including code that would traditionally sit in `internal/`, so the tool stays extensible.
- `internal/` is the instruction manual: it only wires bricks from `pkg/` together, such as the session factory. It defines no bricks of its own.
- `cmd/` builds the model: `cmd/unifi/commands` exposes the wiring as cobra commands, `cmd/unifi/internal` holds helpers shared by commands, and `cmd/unifi/testing` holds the golden and end-to-end suites.
- `api/` holds the API definitions: resource types, manifest kinds, and the generated JSON schemas.

Dependencies point one way:

```mermaid
flowchart LR
  cmd["cmd/"] --> internal["internal/"] --> pkg["pkg/"] --> api["api/"]
```

`depguard` fails the lint when a package under `pkg/` or `api/` imports `internal/` or `cmd/`.

A domain with a seam declares its interface next to the thing it abstracts, not at the consumer:

```text
pkg/client/unifi/
  interface.go     the interface and the types it speaks
  unifi/           the real implementation
  unifiotel/       the same interface, wrapped with OpenTelemetry spans
  mocks/           the hand-written mock
```

The terminal UI follows the same idea in three layers: `pkg/tui/theme` holds the design tokens, `pkg/tui/component/<name>` holds one pure `Render` per component, and `pkg/tui/views/<screen>` assembles components into a screen.
Commands never call `lipgloss` directly.

## Add a component with goldens

A component is one package under `pkg/tui/component/` that renders a value over a `theme.Theme`.
`pkg/tui/component/table` is the one to copy from.

1. Create `pkg/tui/component/<name>/` with the component, its functional options in `options.go`, and a doc comment on the package.
1. Keep `Render` pure: no I/O, no `time.Now()`, no reads of the terminal. Everything it needs arrives through the constructor and its options.
1. Write a table-driven test that renders each case and compares it with a golden file through `pkg/tui/tuitest`.
1. Record the goldens:

   ```bash
   go test ./pkg/tui/component/<name>/ -update
   ```

1. Read the new files under `testdata/` before committing them. A golden is a claim that this output is correct, and `-update` records whatever the code prints.

When a golden test fails after a change, look at the diff first.
Run `mise run test:update` only once you know the new output is the intended one.

## Add a resource kind

A resource kind is something `get`, `describe`, `apply`, `diff`, and `export` can address, such as a network or a firewall rule.

1. Define the type under `api/v1alpha1/`, with a doc comment on every exported field. The comments become the descriptions in the JSON schema.
1. Register a descriptor for the kind in `pkg/resource/registry.go`: its name and aliases, the API family and path, the ID and name fields, and the columns of its table.
1. Add the client methods to the interface in `pkg/client/unifi/interface.go`, then to the implementation, the OpenTelemetry decorator, and the mock. The `var _ Interface = (*Impl)(nil)` assertions tell you what is still missing.
1. Serve the kind from the mock controller in `pkg/mockcontroller/`, with fixture data, so the end-to-end suite can reach it.
1. Expose it as a subject under `cmd/unifi/commands/commands/<subject>/`, following the [command layout](.claude/rules/cmd-layout.md), and wire it in `commands/root.go`.
1. Add a row to `cmd/unifi/testing/golden_test.go`, record its golden, and add an end-to-end spec.
1. Run `mise run schema` and `mise run docs:reference`, and commit what they change.

## Run the end-to-end suite

The end-to-end tests are a Ginkgo suite in `cmd/unifi/testing/e2e`, guarded by the build tag `e2e`.
They run the real `unifi` binary against `unifi-mock`, the mock controller, in Docker.

```bash
mise run e2e
```

The task builds both binaries, starts the mock controller with docker compose, runs the suite, and tears the stack down again, also when the suite fails.

To iterate on a single spec, keep the controller running:

```bash
mise run build
mise run e2e:up
UNIFI_E2E_URL=https://localhost:8443 \
UNIFI_E2E_API_KEY=demo-api-key \
UNIFI_E2E_BINARY="$PWD/bin/unifi" \
  ginkgo run -tags e2e --focus "clients" ./cmd/unifi/testing/e2e
mise run e2e:down
```

A separate contract suite checks the client against a real controller.
It runs nightly in CI and skips itself unless `UNIFI_CONTRACT_API_KEY` is set:

```bash
docker compose --profile real up -d
UNIFI_CONTRACT_API_KEY=<key> mise run test:contract
```

## Documentation

The documentation website lives in `docs/` and follows the Diátaxis model: `getting-started` holds tutorials, `guides` holds how-to guides, `reference` holds reference material, and `understanding` holds explanations.
Preview it with `mise run docs:dev`, and run `mise run lint:md` and `mise run docs:build` before opening a pull request.

## Commits and pull requests

Pull request titles follow [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/), because pull requests are squash-merged and release-please derives the next version and the changelog from the titles.

- `feat:` adds a feature and bumps the minor version.
- `fix:` fixes a bug and bumps the patch version.
- `feat!:` or `fix!:` marks a breaking change.
- `docs:`, `test:`, `refactor:`, `chore:`, and `ci:` do not trigger a release.

Before you open a pull request, run `mise run check`, and `mise run e2e` if you touched commands or the client.

## Releases

Releases are automated.
After changes land on `main`, release-please opens or updates a release pull request with the next version and the changelog.
Merging that pull request creates the tag and the GitHub release, and GoReleaser then builds the binaries, signs the checksums with cosign, updates the Homebrew cask in `SpechtLabs/homebrew-tap`, and publishes the `unifi-mock` container image.
Do not edit the release pull request by hand; fix the commit titles instead.
