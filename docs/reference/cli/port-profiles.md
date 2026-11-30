---
title: unifi port-profiles
---

Manage switch port profiles.

**Aliases:** `port-profile`

Manage switch port profiles: reusable settings for a switch port, such as
its native network, the tagged VLANs it carries and its PoE mode. Assign a
profile to a port with `unifi ports set`.

This kind is served by the controller's internal API.

## Commands

- [`unifi port-profiles create`](#unifi-port-profiles-create): Create a port profile
- [`unifi port-profiles delete`](#unifi-port-profiles-delete): Delete one or more port profiles
- [`unifi port-profiles describe`](#unifi-port-profiles-describe): Show every field of one port profile
- [`unifi port-profiles edit`](#unifi-port-profiles-edit): Edit a port profile in your editor
- [`unifi port-profiles get`](#unifi-port-profiles-get): List the port profiles, or show one
- [`unifi port-profiles set`](#unifi-port-profiles-set): Change fields of a port profile

## unifi port-profiles create

Create a port profile.

**Usage**

```text
unifi port-profiles create <name> [flags]
```

Create a port profile from flags, from a file, or from both.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list.
`-f` reads a manifest or a bare spec (`-f -` reads standard input); flags
are applied on top of it. With a manifest that carries metadata.name, the
name argument can be left out.

The quickest way to a valid spec is an existing object:
`unifi port-profiles get <name> --output yaml`.

**Examples**

```sh
unifi port-profiles create IoT --forward native --poe auto
unifi port-profiles create IoT --filename port-profiles.yaml
unifi port-profiles create IoT -f - < spec.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `-f`, `--filename <file>` | read the object from a manifest or spec file; - reads standard input |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--forward <string>` | which networks the port carries, such as all, native, customize, disabled |
| `--isolation` | whether the port is isolated from other isolated ports; turn it off with --isolation=false |
| `--poe <string>` | PoE mode, such as auto, off, passthrough, 24v |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `-y`, `--yes` | do not ask for confirmation |

## unifi port-profiles delete

Delete one or more port profiles.

**Usage**

```text
unifi port-profiles delete <name>... [flags]
```

**Aliases:** `rm`

Delete one or more port profiles after confirmation.

Every name is checked before anything is deleted, so a typo deletes
nothing. Pass `--yes` to skip the confirmation, as scripts must.
When several objects share a name, `--id` picks the one to delete.

**Examples**

```sh
unifi port-profiles delete IoT
unifi port-profiles delete IoT --yes
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi port-profiles describe

Show every field of one port profile.

**Usage**

```text
unifi port-profiles describe <name> [flags]
```

Show every field of one port profile.

The kinds people look at most are laid out in words, with references
shown by name; the others list their fields under the paths that
`unifi port-profiles set <name> --set <path>=<value>` takes. `--output yaml` always
prints the complete object as the controller spells it.

Secrets such as passphrases and keys read `<redacted>`. `--show-secrets`
prints them in `--output yaml` and `--output json`, never in the text view.
When several objects share the name, `--id` picks one.

**Examples**

```sh
unifi port-profiles describe IoT
unifi port-profiles describe IoT --output json
unifi port-profiles describe --id <id>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |

## unifi port-profiles edit

Edit a port profile in your editor.

**Usage**

```text
unifi port-profiles edit <name> [flags]
```

Open a port profile as a YAML manifest in your editor and apply it on save.

The editor is taken from $VISUAL, then $EDITOR, then `vi`. What you save
becomes the object's new state: removing a field removes it. Closing
without changes, or emptying the file, cancels the edit.

Secrets such as passphrases and keys are shown as `<redacted>`. Leave that
as it is to keep a secret, or type a new value over it to change it.

When the result is not a valid manifest or the controller rejects it,
your edits are kept in a file whose path is printed, so nothing is lost.

**Examples**

```sh
unifi port-profiles edit IoT
unifi port-profiles edit IoT   # with EDITOR="code --wait"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi port-profiles get

List the port profiles, or show one.

**Usage**

```text
unifi port-profiles get [name] [flags]
```

**Aliases:** `list`, `ls`

List the port profiles of the site, or show the one named by the argument.

`--output wide` adds columns and the object IDs. `--output yaml` and
`--output json` print manifests that `unifi apply -f -` accepts unchanged.

`--show-secrets` keeps passphrases, keys and other secrets in `--output yaml`
and `--output json`; without it they read `<redacted>`, which `unifi apply`
understands as "keep the current value". Tables never show secrets.

`--filter` takes comma-separated terms such as `enabled=true,name~guest` or a
bare word that matches any text field. Fields are the object's own, as shown
by `--output yaml`, plus `name` and `id`. `--sort` takes a column: name, forward, poe, native-network, isolation,
or any field path.

**Examples**

```sh
unifi port-profiles get
unifi port-profiles get --output wide
unifi port-profiles get IoT --output yaml
unifi port-profiles get --filter 'poe_mode=off'
unifi port-profiles get --output yaml > port-profiles.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--filter <string>` | filter expression, such as 'enabled=true,name~guest' |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--reverse` | reverse the sort order |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |
| `--sort <string>` | sort by a column or field path: name, forward, poe, native-network, isolation |

## unifi port-profiles set

Change fields of a port profile.

**Usage**

```text
unifi port-profiles set <name> [flags]
```

Change fields of a port profile and show what changed.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list
(a list replaces the whole field). `--unset path` removes a field.
`--dry-run` shows the change without making it.

Find the field paths with `unifi port-profiles get <name> --output yaml`.

**Examples**

```sh
unifi port-profiles set IoT --poe off
unifi port-profiles set IoT --set <path>=<value> --dry-run
unifi port-profiles set IoT --unset <path>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--dry-run` | show what would change without changing it |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--forward <string>` | which networks the port carries, such as all, native, customize, disabled |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--isolation` | whether the port is isolated from other isolated ports; turn it off with --isolation=false |
| `--poe <string>` | PoE mode, such as auto, off, passthrough, 24v |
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
