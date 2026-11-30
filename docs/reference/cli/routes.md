---
title: unifi routes
---

Manage static routes.

**Aliases:** `route`, `static-routes`

Manage static routes: destinations the gateway reaches through a next hop
instead of its default route, as found under Settings \> Routing.

This kind is served by the controller's internal API.

## Commands

- [`unifi routes create`](#unifi-routes-create): Create a static route
- [`unifi routes delete`](#unifi-routes-delete): Delete one or more static routes
- [`unifi routes describe`](#unifi-routes-describe): Show every field of one static route
- [`unifi routes disable`](#unifi-routes-disable): Disable a static route
- [`unifi routes edit`](#unifi-routes-edit): Edit a static route in your editor
- [`unifi routes enable`](#unifi-routes-enable): Enable a static route
- [`unifi routes get`](#unifi-routes-get): List the static routes, or show one
- [`unifi routes set`](#unifi-routes-set): Change fields of a static route

## unifi routes create

Create a static route.

**Usage**

```text
unifi routes create <name> [flags]
```

Create a static route from flags, from a file, or from both.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list.
`-f` reads a manifest or a bare spec (`-f -` reads standard input); flags
are applied on top of it. With a manifest that carries metadata.name, the
name argument can be left out.

The quickest way to a valid spec is an existing object:
`unifi routes get <name> --output yaml`.

**Examples**

```sh
unifi routes create "Lab behind Proxmox" --destination 10.99.0.0/24 --next-hop 192.168.40.11
unifi routes create "Lab behind Proxmox" -f static-routes.yaml
unifi routes create "Lab behind Proxmox" -f - < spec.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--destination <string>` | destination subnet in CIDR notation |
| `--distance <int>` | administrative distance; lower wins (1 to 255) |
| `--enabled` | whether the route is installed |
| `-f`, `--file <file>` | read the object from a manifest or spec file; - reads standard input |
| `--next-hop <string>` | address of the router that reaches the destination |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |

## unifi routes delete

Delete one or more static routes.

**Usage**

```text
unifi routes delete <name>... [flags]
```

**Aliases:** `rm`

Delete one or more static routes after confirmation.

Every name is checked before anything is deleted, so a typo deletes
nothing. Pass `--yes` to skip the confirmation, as scripts must.
When several objects share a name, `--id` picks the one to delete.

**Examples**

```sh
unifi routes delete "Lab behind Proxmox"
unifi routes delete "Lab behind Proxmox" --yes
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi routes describe

Show every field of one static route.

**Usage**

```text
unifi routes describe <name> [flags]
```

Show every field of one static route.

The labels are the object's own field paths, so each can be passed to
`unifi routes set <name> --set <path>=<value>` unchanged.

Secrets such as passphrases and keys read `<redacted>`. `--show-secrets`
prints them in `--output yaml` and `--output json`, never in the text view.
When several objects share the name, `--id` picks one.

**Examples**

```sh
unifi routes describe "Lab behind Proxmox"
unifi routes describe "Lab behind Proxmox" --output json
unifi routes describe --id <id>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |

## unifi routes disable

Disable a static route.

**Usage**

```text
unifi routes disable <name> [flags]
```

Disable a static route. It is a shortcut for
`unifi routes set <name> --set enabled=false`.

**Examples**

```sh
unifi routes disable "Lab behind Proxmox"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |

## unifi routes edit

Edit a static route in your editor.

**Usage**

```text
unifi routes edit <name> [flags]
```

Open a static route as a YAML manifest in your editor and apply it on save.

The editor is taken from $VISUAL, then $EDITOR, then `vi`. What you save
becomes the object's new state: removing a field removes it. Closing
without changes, or emptying the file, cancels the edit.

Secrets such as passphrases and keys are shown as `<redacted>`. Leave that
as it is to keep a secret, or type a new value over it to change it.

When the result is not a valid manifest or the controller rejects it,
your edits are kept in a file whose path is printed, so nothing is lost.

**Examples**

```sh
unifi routes edit "Lab behind Proxmox"
unifi routes edit "Lab behind Proxmox"   # with EDITOR="code --wait"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |

## unifi routes enable

Enable a static route.

**Usage**

```text
unifi routes enable <name> [flags]
```

Enable a static route. It is a shortcut for
`unifi routes set <name> --set enabled=true`.

**Examples**

```sh
unifi routes enable "Lab behind Proxmox"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |

## unifi routes get

List the static routes, or show one.

**Usage**

```text
unifi routes get [name] [flags]
```

**Aliases:** `list`, `ls`

List the static routes of the site, or show the one named by the argument.

`--output wide` adds columns and the object IDs. `--output yaml` and
`--output json` print manifests that `unifi apply -f -` accepts unchanged.

`--show-secrets` keeps passphrases, keys and other secrets in `--output yaml`
and `--output json`; without it they read `<redacted>`, which `unifi apply`
understands as "keep the current value". Tables never show secrets.

`--filter` takes comma-separated terms such as `enabled=true,name~guest` or a
bare word that matches any text field. Fields are the object's own, as shown
by `describe`, plus `name` and `id`. `--sort` takes a column: name, destination, next-hop, distance, enabled,
or any field path.

**Examples**

```sh
unifi routes get
unifi routes get --output wide
unifi routes get "Lab behind Proxmox" --output yaml
unifi routes get --filter 'Lab behind Proxmox'
unifi routes get --output yaml > static-routes.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `-f`, `--filter <string>` | filter expression, such as 'enabled=true,name~guest' |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--reverse` | reverse the sort order |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |
| `--sort <string>` | sort by a column or field path: name, destination, next-hop, distance, enabled |

## unifi routes set

Change fields of a static route.

**Usage**

```text
unifi routes set <name> [flags]
```

Change fields of a static route and show what changed.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list
(a list replaces the whole field). `--unset path` removes a field.
`--dry-run` shows the change without making it.

Find the field paths with `unifi routes describe <name>`.

**Examples**

```sh
unifi routes set "Lab behind Proxmox" --distance 5
unifi routes set "Lab behind Proxmox" --set <path>=<value> --dry-run
unifi routes set "Lab behind Proxmox" --unset <path>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--destination <string>` | destination subnet in CIDR notation |
| `--distance <int>` | administrative distance; lower wins (1 to 255) |
| `--dry-run` | show what would change without changing it |
| `--enabled` | whether the route is installed |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--next-hop <string>` | address of the router that reaches the destination |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--unset <path>` | clear a field by its path, repeatable: the controller's internal API keeps the key and stores an empty value |

## Global flags

These flags are accepted by every command.

| Flag | Description |
| --- | --- |
| `--color-scheme <string>` | color scheme: auto, dark or light |
| `--context <string>` | context to use instead of the current one |
| `-o`, `--output <string>` | output format: text, wide, json, yaml |
| `-s`, `--site <string>` | site to act on instead of the context's default site |
| `--theme <string>` | theme to render with instead of the configured one |
