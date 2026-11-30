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
| `mise run lint:json` | Checks that every tracked JSON file parses |
| `mise run lint:actions` | Lints the GitHub Actions workflows with actionlint and shellcheck |
| `mise run test` | Runs unit and golden tests with the race detector |
| `mise run test:update` | Re-records golden files |
| `mise run e2e` | Runs the Ginkgo suite against the mock controller |
| `mise run schema` | Regenerates the JSON schemas under `api/schema/` |
| `mise run docs:reference` | Regenerates the CLI reference under `docs/reference/cli/` |
| `mise run docs:casts` | Re-records the terminal casts of the documentation website |
| `mise run docs:routes` | Regenerates `docs/.routes.txt`, the list of pages CI compares the built site against. Run it after adding, removing or moving a docs page |
| `mise run docs:check` | Builds the website and fails when its pages moved away from `docs/.routes.txt` |
| `mise run generated:check` | Fails when the schemas, the CLI reference or `docs/.routes.txt` are out of date |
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
Preview it with `mise run docs:dev`, and run `mise run lint:md` and `mise run docs:check` before opening a pull request.

Three parts of the documentation are generated, and CI fails when they're stale (`mise run generated:check`):

- the JSON schemas, by `mise run schema`;
- the CLI reference under `docs/reference/cli/`, by `mise run docs:reference`;
- `docs/.routes.txt`, the list of pages the website serves, by `mise run docs:routes`.

The last one is a drift guard.
A theme or VuePress update can move every page to another URL and still build green, which would break every link to the site.
`mise run docs:check` compares a fresh build with the list, so such a change shows up as a diff.
When you add, move or remove a page on purpose, run `mise run docs:routes` and commit the result.

### Terminal casts

The recordings on the website are asciicast files under `docs/.vuepress/public/casts/`, one per scenario file in `hack/casts/`.
A scenario lists the commands to type, the keys to press in an interactive program, and the pauses between them.
Re-record them after a change to what a command prints:

```bash
mise run docs:casts                  # all of them
mise run docs:casts -- -only ports   # one scenario
mise run docs:casts:check            # check the committed casts without recording
```

The task builds both binaries and runs `hack/castrec`, which starts a fresh mock controller for every scenario, on `localhost:8443`, and drives the real `unifi` binary on a pseudo-terminal.
Nothing of your own setup is involved: the recorder builds the environment from nothing, keeps the configuration and the credentials in a scratch directory, and draws the prompt itself.

Every cast is checked before the task succeeds.
It has to be valid, colored and between 10 and 45 seconds long, it has to leave the alternate screen, and it must not contain your user name, host name, home directory or an address outside the demo data's ranges.

Embed a cast in a page with the `cast` container, and keep a static `console` excerpt next to it for readers who don't play recordings:

```md
::: cast src=/casts/ports.cast title="Manage switch ports by name" rows=44
:::
```

`rows` has to be the `rows` of the scenario, or the player crops the recording.
The container and the player come from [docs-kit](https://github.com/SpechtLabs/docs-kit), like the other components of the website.

## Commits and pull requests

Pull request titles follow [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/), because pull requests are squash-merged and release-please derives the next version and the changelog from the titles.

- `feat:` adds a feature and bumps the minor version.
- `fix:` fixes a bug and bumps the patch version.
- `feat!:` or `fix!:` marks a breaking change.
- `docs:`, `test:`, `refactor:`, `chore:`, and `ci:` do not trigger a release.

Before you open a pull request, run `mise run check`, and `mise run e2e` if you touched commands or the client.

## CI

`.github/workflows/checks.yaml` holds every check as one reusable workflow.
`build.yaml` calls it for pull requests and `release.yaml` calls it for pushes to `main`, so a commit is checked by the same jobs wherever it shows up.

A first job looks at the changed paths and decides what a pull request needs.
A change under `docs/` runs the documentation build and the text linters; a change to Go code, to `hack/`, to test data or to a path nobody thought of runs everything.
On `main` nothing is skipped, because the release is published from what these jobs checked.

One job, "CI passed", sums the others up.
It's the check a branch protection rule requires, so a skipped job never blocks a merge and a failed one always does.
Each Go job keeps its own module and build cache, keyed by the dependency set.

`.github/rulesets/` holds the branch protection for `main` as files: changes arrive through squash-merged pull requests, "CI passed" is required, history is linear, commits are signed, and force pushes and deletion are off.
Read them as the intended protection; the rulesets take effect when they're imported in the repository's settings.
The pull request title check runs on every pull request but isn't required: release-please opens its release pull requests with `GITHUB_TOKEN` unless `RELEASE_PLEASE_TOKEN` is set, and GitHub starts no `pull_request_target` workflow for those, so a required title check would never report on them.

## Dependency updates

Renovate keeps the pins current, under a few rules worth knowing before you wonder why an update hasn't arrived:

- A release has to be three days old before Renovate proposes it. Security updates are exempt.
- Patch and minor updates merge on their own once CI passes. Major updates wait for approval on the dependency dashboard.
- Updates of the documentation website's dependencies are grouped and never merged automatically, because a theme update can change every URL and still build.
- Some packages are held on purpose. `github.com/spf13/pflag` stays below 1.1.0, which prints every boolean flag as `--flag[=true|false]` and would change every help page. TypeScript and mermaid stay on their current major for the website. The images of the real-controller stack in `docker-compose.yaml` are bumped by hand, after re-checking the mock against the new controller.

The reason for each hold is in `renovate.json`, next to the rule.

## Releases

Releases are automated.
After changes land on `main`, release-please opens or updates a release pull request with the next version and the changelog.
Merging that pull request creates the tag and the GitHub release, and GoReleaser then builds the binaries, signs the checksums with cosign, updates the Homebrew cask in `SpechtLabs/homebrew-tap`, and publishes the `unifi-mock` container image.
Do not edit the release pull request by hand; fix the commit titles instead.
