---
title: Use unifi-cli from AI agents
createTime: 2026/11/30 10:00:00
---

unifi-cli is built to be driven by a coding agent as much as by a person.
Every command has a machine-readable output, nothing needs a terminal once you're signed in, and the commands that change the network refuse to run unattended unless told to.

This guide covers the agent plugin, and then the contract an agent, or any script, can rely on.

## Install the plugin

The repository ships a plugin for Claude Code and for Codex.
It bundles three skills that load on demand:

| Skill | Teaches |
| --- | --- |
| `unifi` | the grammar, discovering contexts and sites, reading safely, filters, changing things with confirmation, port management |
| `unifi-config-as-code` | the export, diff and apply workflow with manifests |
| `unifi-troubleshooting` | diagnosing connection and permission errors, and network problems such as weak signal or offline devices |

For Claude Code:

```text
/plugin marketplace add SpechtLabs/unifi-cli
/plugin install unifi@unifi-cli
```

For Codex, from a checkout of the repository:

```text
codex plugin marketplace add .agents/plugins
codex plugin install unifi
```

The plugin needs the `unifi` binary on `PATH` and at least one context that is signed in.
Agents can't complete the interactive `unifi login`, so sign in yourself first, or give the agent's environment a configuration file and `UNIFI_API_KEY`.

## Give the agent the right key

Decide what the agent may do before it starts, and enforce that with the key.

An API key inherits the role of the administrator who created it.
For an agent that should diagnose and report, create the key as a view-only administrator: every read works, and every change fails with a clear message, whatever the agent tries.
Hand out a full-access key only for sessions where you want changes made, and give that agent its own administrator so the audit log (`unifi events get --audit`) shows what it did.

A separate context for the agent keeps this tidy:

```bash
UNIFI_API_KEY="$READONLY_KEY" unifi login --local --address https://192.168.1.1 \
  --ca-file udm.pem --name agent-ro --no-switch
```

## The contract

### Output

Pass `--output json` (or `-o json`) on every command an agent parses.

- JSON and YAML go to standard output with no decoration: no colors, no hints, no progress text.
- A list prints an array, and a single object prints an object. `unifi clients get` is an array; `unifi clients get nas` is one object.
- Configuration subjects print manifests, the same shape `unifi apply` reads.
- Commands that change something print a result object as well, so an agent can confirm what happened without re-reading.
- Errors go to standard error as text, with advice lines. They are meant to be read, by a person or a model, and aren't JSON.

The default `text` format is for people.
Its columns are truncated to the terminal width and its layout may change between releases, so don't parse it.

### Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success. For `unifi diff`: no differences. |
| 1 | The command failed. |
| 2 | `unifi diff` found differences. |
| 130 | The command was interrupted. |

### Nothing interactive, unless asked

Without a terminal on standard input, unifi-cli never prompts.
A command that would ask a question fails instead and says which flag answers it:

```console
$ unifi devices restart "AP Office" < /dev/null
✗ This action needs confirmation, and no terminal is attached to ask.

  Advice:
    • Pass `--yes` to confirm.
```

That makes `--yes` the explicit switch for "a human approved this".
The verbs that need it are the ones that take something offline or destroy something: `delete`, `forget`, `restart`, `upgrade`, `block`, `ports disable`, cutting PoE on a port that powers something, and `apply --prune`.

Three commands are interactive by nature and aren't for agents: `unifi dashboard` and `unifi topology --watch` (full-screen views), and `unifi shell` without `--command`.
Their one-shot forms are fine: `unifi dashboard --output json`, `unifi topology --output json`, `unifi shell -c "..."`.

### Looking before changing

Every way of changing configuration has a preview that touches nothing:

| Change | Preview |
| --- | --- |
| `unifi <subject> set ...` | add `--dry-run` |
| `unifi settings <shortcut> set ...` | add `--dry-run` |
| `unifi apply -f ...` | `unifi diff -f ...`, or `apply --dry-run` |

Port and device actions (`ports poe`, `ports set`, `devices restart`) have no dry run; their preview is reading the current state with `unifi ports get <device> <port> --output json`.

Note that `unifi apply` creates and updates without asking.
Only deletions (`--prune`) need `--yes`.
An agent should therefore always run `unifi diff` first and show the result to the person it works for.

### Being explicit about the target

`--context` and `--site` work on every command.
An agent should pass both on anything that changes the network, so the target is in the command line it shows you and never depends on which context happens to be current.

```bash
unifi --context home --site Default ports poe "Core Switch" "Camera Driveway" cycle --yes
```

### Discovering what exists

Agents shouldn't guess names.
These commands list what there is, cheaply:

```bash
unifi ctx get --output json            # contexts, with the current one marked
unifi sites get --output json          # sites of the controller
unifi resources get --output json      # configuration kinds, their commands and API family
unifi dashboard --list-widgets --output json
unifi <subject> --help                 # verbs of a subject
```

Field names for `--filter` are the JSON field names of the objects, and a misspelled field fails with the list of valid ones.

## Rate limits and politeness

An agent can issue commands faster than a person, and each command is at least two API requests.
Controllers rate-limit, the cloud connector more so.
unifi-cli retries read requests that hit a limit, up to three attempts with backoff; writes are never retried.

One `unifi clients get --output json` followed by local filtering with `jq` beats twenty filtered calls.

## Without the plugin

The plugin is a convenience.
Any agent that can run shell commands can use unifi-cli with a short instruction along these lines:

```text
Use the `unifi` CLI for anything about the UniFi network. Grammar: `unifi <subject> <verb>`.
Always pass `--output json`. List contexts and sites first; never guess names.
Read before you change. Show me the `--dry-run` or `unifi diff` output and wait for my go-ahead
before running anything with `--yes`.
```

The full skill text is in the repository under [`plugins/unifi/skills`](https://github.com/SpechtLabs/unifi-cli/tree/main/plugins/unifi/skills).
