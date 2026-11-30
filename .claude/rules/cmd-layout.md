---
description: "File/type layout for cobra command packages under cmd/unifi — which of the two package shapes to use and how to split files within it"
paths:
  - cmd/unifi/**/*.go
---

# cmd/unifi command package layout

[The Go rules](go.md#cobra-commands) cover command behavior.
This rule defines the singleton and subject package layouts used by `unifi`.
Subjects keep per-verb files within one package.

## Tree

```text
cmd/unifi/
  main.go                 signal context, streams, build metadata, exit code
  commands/
    root.go               NewRoot: the only place that composes commands
    options.go            root dependencies (deps / Option / resolveDeps)
    commands/
      version/            singleton
      clients/            subject
      settings/           nested subject
        wifi/             child subject
  internal/               helpers shared by cmd/ only (support, completion)
  testing/                golden tests and the ginkgo e2e suite
```

## Pick the shape by grammar role, not verb count

`commands/root.go` composes two kinds of top-level command:

- **Singleton** — a standalone root action with no noun/verb split: `login`, `logout`, `version`, `apply`, `diff`, `export`, `dashboard`, `topology`, `shell`, `completion`.
- **Subject** — a noun in the subject-first grammar `unifi <subject> <verb>`: `ctx`, `sites`, `clients`, `devices`, `ports`, `networks`, `wifi`, `firewall`, `events`, `users`, `config`, `theme`, `prompt`.

Verb count does not decide this.
A subject with one verb is still a subject package, because a second verb could land there later.
Never collapse a subject into a singleton because it currently has one verb, and never give a singleton a structural parent it does not need.

## Verbs

Use the shared verb vocabulary so the grammar stays predictable:
`get` (list, or one by name), `describe`, `create`, `set` (patch fields), `delete`, plus domain verbs (`restart`, `adopt`, `block`, `poe`, `cycle`, `use`).
`list` and `ls` are aliases of `get`, `rm` is an alias of `delete`.

## Singleton package: `config` / `newConfig`

Two files only:

- `command.go` — `NewCommand(options ...Option) *cobra.Command` builds the `cobra.Command` directly (Use/Short/Args/flags/RunE). No `AddCommand`.
- `options.go` — unexported `config` struct, `type Option func(*config)`, `With*` setters, `newConfig(options ...Option) *config` resolving over production defaults.

Canonical: `commands/commands/version/{command,options}.go`.

## Subject package: `options` / `resolveOptions` + per-verb files

- `command.go` — `NewCommand(optionFunctions ...Option) *cobra.Command` is purely structural: resolve subject options, set Use/Short/GroupID/Aliases, then only `cmd.AddCommand(new<Verb>Command(opts), ...)`. No RunE, no flags of its own, no per-verb logic.
- `options.go` — unexported `options` struct holding only the immutable collaborators shared by every verb (the session factory, help group). Never flag-backed state: that belongs to the verb.
- `<verb>.go` per verb — `new<Verb>Command(opts *options) *cobra.Command` takes the already-resolved subject options, builds the verb's `cobra.Command`, and delegates to `run<Verb>(cmd *cobra.Command, cfg *<verb>Config) error`.
- A verb's flag-backed fields live in a `<verb>Config` struct at the top of `<verb>.go`; split it into `<verb>_options.go` once it grows beyond a handful of fields.
- Rendering is not a verb concern: a verb's screen lives in `pkg/tui/views/<screen>` and the verb calls it.

Canonical: `commands/commands/clients/{command,options,get}.go`.

## Nested subjects

A subject that only groups other subjects keeps each child subject in its own sub-package below it (`settings/wifi`, `firewall/zones`).
The parent's `command.go` adds the children's `NewCommand(...)` instead of verbs.
Every structural parent gets `cobra.NoArgs` and a run that only shows its help, so `unifi clients bogus` fails instead of printing help and exiting 0.

## Tests

- `<verb>_test.go` mirrors `<verb>.go` and drives the command through cobra with a mock client.
- New CLI behavior gets a row in `cmd/unifi/testing/golden_test.go` plus a golden under `testdata/`.

## Composition root

- Wire every subject and singleton only from `commands/root.go` (`NewRoot`) and `commands/options.go`. No other file constructs a subject or singleton command.
- Load shared data (configuration, theme, session factory) once in `NewRoot` and thread it down via options.
- Give each subject and singleton package a doc comment on its lead file stating what it does.
