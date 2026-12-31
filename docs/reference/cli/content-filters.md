---
title: unifi content-filters
---

Manage content filters.

**Aliases:** `content-filter`, `content-filtering`

Manage content filters: block site categories, ads and single domains, and
enforce safe search, for selected networks or clients, optionally on a
schedule.

Categories, networks, clients, the allow and block lists and safe search
are lists; a list replaces the whole field.

This kind is served by the controller's internal v2 API, whose shape can
change between UniFi Network versions.

## Commands

- [`unifi content-filters create`](#unifi-content-filters-create): Create a content filter
- [`unifi content-filters delete`](#unifi-content-filters-delete): Delete one or more content filters
- [`unifi content-filters describe`](#unifi-content-filters-describe): Show every field of one content filter
- [`unifi content-filters disable`](#unifi-content-filters-disable): Disable a content filter
- [`unifi content-filters edit`](#unifi-content-filters-edit): Edit a content filter in your editor
- [`unifi content-filters enable`](#unifi-content-filters-enable): Enable a content filter
- [`unifi content-filters get`](#unifi-content-filters-get): List the content filters, or show one
- [`unifi content-filters set`](#unifi-content-filters-set): Change fields of a content filter

## unifi content-filters create

Create a content filter.

**Usage**

```text
unifi content-filters create <name> [flags]
```

Create a content filter from flags, from a file, or from both.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list.
`-f` reads a manifest or a bare spec (`-f -` reads standard input); flags
are applied on top of it. With a manifest that carries metadata.name, the
name argument can be left out.

The quickest way to a valid spec is an existing object:
`unifi content-filters get <name> --output yaml`.

**Examples**

```sh
unifi content-filters create "Ad Blocking" --set categories=[ADVERTISEMENT]
unifi content-filters create "Ad Blocking" --filename content-filters.yaml
unifi content-filters create "Ad Blocking" -f - < spec.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--enabled` | whether the filter is active; turn it off with --enabled=false |
| `-f`, `--filename <file>` | read the object from a manifest or spec file; - reads standard input |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `-y`, `--yes` | do not ask for confirmation |

## unifi content-filters delete

Delete one or more content filters.

**Usage**

```text
unifi content-filters delete <name>... [flags]
```

**Aliases:** `rm`

Delete one or more content filters after confirmation.

Every name is checked before anything is deleted, so a typo deletes
nothing. Pass `--yes` to skip the confirmation, as scripts must.
When several objects share a name, `--id` picks the one to delete.

**Examples**

```sh
unifi content-filters delete "Ad Blocking"
unifi content-filters delete "Ad Blocking" --yes
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi content-filters describe

Show every field of one content filter.

**Usage**

```text
unifi content-filters describe <name> [flags]
```

Show every field of one content filter.

The kinds people look at most are laid out in words, with references
shown by name; the others list their fields under the paths that
`unifi content-filters set <name> --set <path>=<value>` takes. `--output yaml` always
prints the complete object as the controller spells it.

Secrets such as passphrases and keys read `<redacted>`. `--show-secrets`
prints them in `--output yaml` and `--output json`, never in the text view.
When several objects share the name, `--id` picks one.

**Examples**

```sh
unifi content-filters describe "Ad Blocking"
unifi content-filters describe "Ad Blocking" --output json
unifi content-filters describe --id <id>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |

## unifi content-filters disable

Disable a content filter.

**Usage**

```text
unifi content-filters disable <name> [flags]
```

Disable a content filter. It is a shortcut for
`unifi content-filters set <name> --set enabled=false`.

**Examples**

```sh
unifi content-filters disable "Ad Blocking"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi content-filters edit

Edit a content filter in your editor.

**Usage**

```text
unifi content-filters edit <name> [flags]
```

Open a content filter as a YAML manifest in your editor and apply it on save.

The editor is taken from $VISUAL, then $EDITOR, then `vi`. What you save
becomes the object's new state: removing a field removes it. Closing
without changes, or emptying the file, cancels the edit.

Secrets such as passphrases and keys are shown as `<redacted>`. Leave that
as it is to keep a secret, or type a new value over it to change it.

When the result is not a valid manifest or the controller rejects it,
your edits are kept in a file whose path is printed, so nothing is lost.

**Examples**

```sh
unifi content-filters edit "Ad Blocking"
unifi content-filters edit "Ad Blocking"   # with EDITOR="code --wait"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi content-filters enable

Enable a content filter.

**Usage**

```text
unifi content-filters enable <name> [flags]
```

Enable a content filter. It is a shortcut for
`unifi content-filters set <name> --set enabled=true`.

**Examples**

```sh
unifi content-filters enable "Ad Blocking"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi content-filters get

List the content filters, or show one.

**Usage**

```text
unifi content-filters get [name] [flags]
```

**Aliases:** `list`, `ls`

List the content filters of the site, or show the one named by the argument.

`--output wide` adds columns and the object IDs. `--output yaml` and
`--output json` print manifests that `unifi apply -f -` accepts unchanged.

`--show-secrets` keeps passphrases, keys and other secrets in `--output yaml`
and `--output json`; without it they read `<redacted>`, which `unifi apply`
understands as "keep the current value". Tables never show secrets.

`--filter` takes a filter expression such as `enabled && name contains "guest"`.
Fields are the object's own, as shown by `--output yaml`, plus `name` and `id`.
`--sort` takes a column: name, categories, networks, schedule, enabled,
or any field path.

**Examples**

```sh
unifi content-filters get
unifi content-filters get --output wide
unifi content-filters get "Ad Blocking" --output yaml
unifi content-filters get --filter 'enabled'
unifi content-filters get --output yaml > content-filters.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--filter <string>` | filter expression, such as 'enabled && name contains "guest"' |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--reverse` | reverse the sort order |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |
| `--sort <string>` | sort by a column or field path: name, categories, networks, schedule, enabled |

## unifi content-filters set

Change fields of a content filter.

**Usage**

```text
unifi content-filters set <name> [flags]
```

Change fields of a content filter and show what changed.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list
(a list replaces the whole field). `--unset path` removes a field.
`--dry-run` shows the change without making it.

Find the field paths with `unifi content-filters get <name> --output yaml`.

**Examples**

```sh
unifi content-filters set "Ad Blocking" --set block_list=[ads.example.com]
unifi content-filters set "Ad Blocking" --set <path>=<value> --dry-run
unifi content-filters set "Ad Blocking" --unset <path>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--dry-run` | show what would change without changing it |
| `--enabled` | whether the filter is active; turn it off with --enabled=false |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--unset <path>` | clear a field by its path, repeatable: the controller's internal API keeps the key and stores an empty value |
| `-y`, `--yes` | do not ask for confirmation |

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
