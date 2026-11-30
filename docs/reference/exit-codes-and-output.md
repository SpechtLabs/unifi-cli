---
title: Output formats and exit codes
createTime: 2026/11/30 10:00:00
---

This page is the contract scripts and agents can rely on: what each output format contains, where it goes, and what the exit codes mean.

## Output formats

`--output` (short `-o`) selects the format on every command.
The default is `text`, or whatever `preferences.output` says.

| Format | For | Content |
| --- | --- | --- |
| `text` | people | Tables, key-value views, diagrams. Colored on a terminal. |
| `wide` | people | Like `text`, with more columns. |
| `json` | programs | The complete data as indented JSON. |
| `yaml` | programs and files | The same data as YAML. |

### text and wide

Text output adapts to where it goes.
On a terminal it uses the theme's colors and the terminal's width; in a pipe or a file it has no colors and a built-in default width, which `COLUMNS` overrides.

Cells that don't fit are truncated with `…`, and when a table still doesn't fit, columns are dropped from the right.
That's why `wide` on a narrow terminal can look exactly like `text`.

Relative times ("260d ago"), unit scaling ("38.4 Mbps") and truncation all make text output unsuitable for parsing.
Its layout may also change between releases.
Use `json` or `yaml` for anything a program reads.

Hints, the lines starting with `→`, are part of text output and absent from the machine-readable formats.

### json and yaml

Machine-readable output goes to standard output with nothing else: no colors, no hints, no progress messages.

| Command shape | Prints |
| --- | --- |
| A list (`clients get`, `devices get`, `events get`, `networks get`) | an array, also when it has one element or none |
| One object by name (`clients get nas`, `devices describe <name>`) | one object |
| `ports get` without a device | an array of devices, each with its `ports` |
| `ports get <device>` | an array of ports |
| Configuration subjects (`networks get`, `wifi get <name>`) | [manifests](manifests.md), with `metadata.id` and `status` |
| `export` | manifests without IDs and status; a YAML stream, or a JSON array |
| `diff`, `apply`, `apply --dry-run` | one entry per site with a step per object |
| `set --dry-run` | an array of changes, each with `path`, `old` and `new` |
| Actions (`clients block`, `ports poe`, `devices restart`) | a result object with `status` and what was done |
| `events get --follow` | one JSON object per line, as events arrive |
| `dashboard` | the data behind the widgets, as one object |

Field names are camelCase for unifi-cli's own types (clients, devices, ports, events) and stay stable within a major version.
Inside a manifest's `spec`, field names are the controller's and follow the controller.

Raw values are raw: byte counts in bytes, rates in bits per second, times as RFC 3339 in UTC, durations in nanoseconds.

Secrets read `<redacted>` in machine-readable output as well, unless the command has `--show-secrets` and you pass it.

Because text output isn't for parsing, two commands print a bare value on purpose: `unifi ctx current` prints the context name, and `unifi config get <key>` prints one value.

### Streams

| Stream | Carries |
| --- | --- |
| standard output | the command's result, in the selected format |
| standard error | errors, with their advice and causes |

An error is always text, also with `--output json`.
A failed command prints nothing to standard output, so `unifi clients get -o json | jq` never feeds `jq` half a document.

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | The command succeeded. For `unifi diff`: the site matches the manifests. |
| `1` | The command failed: a usage mistake, an unknown name, a refused or failed request, a missing confirmation. |
| `2` | `unifi diff` found differences. Nothing failed. |
| `130` | The command was interrupted with <kbd>ctrl+c</kbd> or a termination signal. |

A few commands use the exit code as their answer:

| Command | 0 | Non-zero |
| --- | --- | --- |
| `unifi diff -f <files>` | in sync | `2`: drift; `1`: could not compare |
| `unifi prompt --check` | a context is selected | `1`: none is |
| `unifi ctx current` | prints the name | `1`: no context is selected |

An empty list is a success.
`unifi devices get --offline` exits 0 when nothing is offline; test the length of the JSON array to branch on it.

```bash
if unifi diff -f site/ --recursive > /dev/null; then
  echo "in sync"
else
  case $? in
    2) echo "drift" ;;
    *) echo "diff failed" >&2; exit 1 ;;
  esac
fi
```

## Confirmation

Commands that take something offline or delete something ask before they act.

| Situation | Behavior |
| --- | --- |
| On a terminal | The command asks; anything but yes cancels. |
| Without a terminal, without `--yes` | The command fails with exit code 1 before changing anything. |
| With `--yes` | The command proceeds without asking. |

The commands that ask: `delete` on every configuration subject, `clients block`, `clients forget`, `devices restart`, `devices forget`, `devices upgrade`, `ports disable`, `ports set --disable`, `ports cycle`, `ports poe ... off` and `cycle` on a port that powers something, `ctx delete`, `logout`, and `apply --prune` when it would delete.

`unifi apply` without `--prune`, `set` and `create` don't ask.
Their safety net is the preview: `unifi diff`, `apply --dry-run` and `set --dry-run`.

`--force` is a separate, stronger switch that exists on `ports disable` and `ports set` only, for disabling a device's own uplink.
`--yes` doesn't imply it.

## Idempotency

| Command | Run twice |
| --- | --- |
| `get`, `describe`, `export`, `diff` | Read-only. |
| `apply` | The second run changes nothing. |
| `set` | The second run reports no changes. |
| `enable`, `disable`, `ports enable`, `ports poe on` | Safe to repeat. |
| `create` | The second run fails, because the object already exists. Use `apply` for create-or-update. |
| `delete` | The second run fails, because the name no longer exists. |
| `ports cycle`, `devices restart` | Acts again. |
