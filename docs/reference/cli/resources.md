---
title: unifi resources
---

List the configuration kinds unifi can manage.

**Aliases:** `api-resources`, `kinds`

List the configuration kinds unifi can manage: the names manifests use
in their `kind` field, the command that manages each kind, and whether the
kind is served by the official Network API or by the controller's internal
API, whose shape can change between UniFi Network versions.

## Commands

- [`unifi resources get`](#unifi-resources-get): List the configuration kinds, or show one

## unifi resources get

List the configuration kinds, or show one.

**Usage**

```text
unifi resources get [kind] [flags]
```

**Aliases:** `list`, `ls`

List the configuration kinds with the command that manages each, the API
that serves it and the verbs the command offers. `--output wide` adds the
plural that `unifi export` accepts and the API path.

**Examples**

```sh
unifi resources get
unifi resources get --api official
unifi resources get Network --output yaml
unifi resources get --output wide
```

**Flags**

| Flag | Description |
| --- | --- |
| `--api <string>` | only kinds served by this API: official, internal |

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
