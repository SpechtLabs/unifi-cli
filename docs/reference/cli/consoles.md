---
title: unifi consoles
---

List and inspect the consoles of your UI account.

**Aliases:** `console`

List and inspect the UniFi consoles of the UI account behind the selected
context. Consoles are known to cloud accounts only: a context created with
`unifi login --local` talks to exactly one controller.

## Commands

- [`unifi consoles describe`](#unifi-consoles-describe): Show everything the account knows about one console
- [`unifi consoles get`](#unifi-consoles-get): List the consoles of the account, or show one

## unifi consoles describe

Show everything the account knows about one console.

**Usage**

```text
unifi consoles describe <console> [flags]
```

Show one console of the account, named by its name or its ID.

**Examples**

```sh
unifi consoles describe "Dream Machine Pro Max"
unifi consoles describe "Dream Machine Pro Max" --output yaml
```

## unifi consoles get

List the consoles of the account, or show one.

**Usage**

```text
unifi consoles get [console] [flags]
```

**Aliases:** `list`, `ls`

List the consoles the UI account of the selected context can access, with
their model, UniFi OS version and connection to the cloud. The console the
context talks to is marked. Add a context for another console with
`unifi login --console <name>`.

**Examples**

```sh
unifi consoles get
unifi consoles get --output wide
unifi consoles get --context cloud --output json
```

## Global flags

These flags are accepted by every command.

| Flag | Description |
| --- | --- |
| `--color-scheme <string>` | color scheme: auto, dark or light |
| `--context <string>` | context to use instead of the current one |
| `--no-cache` | ask the controller for everything instead of using cached answers |
| `-o`, `--output <string>` | output format: text, wide, json, yaml (table is another name for text) |
| `-s`, `--site <string>` | site to act on instead of the context's default site |
| `--theme <string>` | theme to render with instead of the configured one |
