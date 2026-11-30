---
title: unifi radius
---

Manage RADIUS profiles.

**Aliases:** `radius-profiles`

Manage RADIUS profiles: the authentication and accounting servers that
enterprise WiFi, 802.1X port security and VPN servers ask, as found under
Settings \> Profiles \> RADIUS.

Server lists carry shared secrets and are nested objects; write them with
`edit`, or in a manifest for `unifi apply`.

This kind is served by the controller's internal API.

## Commands

- [`unifi radius create`](#unifi-radius-create): Create a RADIUS profile
- [`unifi radius delete`](#unifi-radius-delete): Delete one or more RADIUS profiles
- [`unifi radius describe`](#unifi-radius-describe): Show every field of one RADIUS profile
- [`unifi radius edit`](#unifi-radius-edit): Edit a RADIUS profile in your editor
- [`unifi radius get`](#unifi-radius-get): List the RADIUS profiles, or show one
- [`unifi radius set`](#unifi-radius-set): Change fields of a RADIUS profile

## unifi radius create

Create a RADIUS profile.

**Usage**

```text
unifi radius create <name> [flags]
```

Create a RADIUS profile from flags, from a file, or from both.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list.
`-f` reads a manifest or a bare spec (`-f -` reads standard input); flags
are applied on top of it. With a manifest that carries metadata.name, the
name argument can be left out.

The quickest way to a valid spec is an existing object:
`unifi radius get <name> --output yaml`.

**Examples**

```sh
unifi radius create Default --vlan=true
unifi radius create Default --filename radius-profiles.yaml
unifi radius create Default -f - < spec.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--builtin-server` | whether the gateway's built-in RADIUS server is used; turn it off with --builtin-server=false |
| `-f`, `--filename <file>` | read the object from a manifest or spec file; - reads standard input |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--vlan` | whether RADIUS may assign clients to VLANs; turn it off with --vlan=false |
| `-y`, `--yes` | do not ask for confirmation |

## unifi radius delete

Delete one or more RADIUS profiles.

**Usage**

```text
unifi radius delete <name>... [flags]
```

**Aliases:** `rm`

Delete one or more RADIUS profiles after confirmation.

Every name is checked before anything is deleted, so a typo deletes
nothing. Pass `--yes` to skip the confirmation, as scripts must.
When several objects share a name, `--id` picks the one to delete.

**Examples**

```sh
unifi radius delete Default
unifi radius delete Default --yes
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi radius describe

Show every field of one RADIUS profile.

**Usage**

```text
unifi radius describe <name> [flags]
```

Show every field of one RADIUS profile.

The kinds people look at most are laid out in words, with references
shown by name; the others list their fields under the paths that
`unifi radius set <name> --set <path>=<value>` takes. `--output yaml` always
prints the complete object as the controller spells it.

Secrets such as passphrases and keys read `<redacted>`. `--show-secrets`
prints them in `--output yaml` and `--output json`, never in the text view.
When several objects share the name, `--id` picks one.

**Examples**

```sh
unifi radius describe Default
unifi radius describe Default --output json
unifi radius describe --id <id>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |

## unifi radius edit

Edit a RADIUS profile in your editor.

**Usage**

```text
unifi radius edit <name> [flags]
```

Open a RADIUS profile as a YAML manifest in your editor and apply it on save.

The editor is taken from $VISUAL, then $EDITOR, then `vi`. What you save
becomes the object's new state: removing a field removes it. Closing
without changes, or emptying the file, cancels the edit.

Secrets such as passphrases and keys are shown as `<redacted>`. Leave that
as it is to keep a secret, or type a new value over it to change it.

When the result is not a valid manifest or the controller rejects it,
your edits are kept in a file whose path is printed, so nothing is lost.

**Examples**

```sh
unifi radius edit Default
unifi radius edit Default   # with EDITOR="code --wait"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi radius get

List the RADIUS profiles, or show one.

**Usage**

```text
unifi radius get [name] [flags]
```

**Aliases:** `list`, `ls`

List the RADIUS profiles of the site, or show the one named by the argument.

`--output wide` adds columns and the object IDs. `--output yaml` and
`--output json` print manifests that `unifi apply -f -` accepts unchanged.

`--show-secrets` keeps passphrases, keys and other secrets in `--output yaml`
and `--output json`; without it they read `<redacted>`, which `unifi apply`
understands as "keep the current value". Tables never show secrets.

`--filter` takes comma-separated terms such as `enabled=true,name~guest` or a
bare word that matches any text field. Fields are the object's own, as shown
by `--output yaml`, plus `name` and `id`. `--sort` takes a column: name, auth-servers, vlan,
or any field path.

**Examples**

```sh
unifi radius get
unifi radius get --output wide
unifi radius get Default --output yaml
unifi radius get --filter 'Default'
unifi radius get --output yaml > radius-profiles.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--filter <string>` | filter expression, such as 'enabled=true,name~guest' |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--reverse` | reverse the sort order |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |
| `--sort <string>` | sort by a column or field path: name, auth-servers, vlan |

## unifi radius set

Change fields of a RADIUS profile.

**Usage**

```text
unifi radius set <name> [flags]
```

Change fields of a RADIUS profile and show what changed.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list
(a list replaces the whole field). `--unset path` removes a field.
`--dry-run` shows the change without making it.

Find the field paths with `unifi radius get <name> --output yaml`.

**Examples**

```sh
unifi radius set Default --vlan=false
unifi radius set Default --set <path>=<value> --dry-run
unifi radius set Default --unset <path>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--builtin-server` | whether the gateway's built-in RADIUS server is used; turn it off with --builtin-server=false |
| `--dry-run` | show what would change without changing it |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--unset <path>` | clear a field by its path, repeatable: the controller's internal API keeps the key and stores an empty value |
| `--vlan` | whether RADIUS may assign clients to VLANs; turn it off with --vlan=false |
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
