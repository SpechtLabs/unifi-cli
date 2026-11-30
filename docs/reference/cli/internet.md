---
title: unifi internet
---

Manage internet (WAN) connections.

**Aliases:** `wan`

Manage the site's internet connections: the WAN uplinks with their
connection type, DNS servers and failover or load-balancing role, as found
under Settings \> Internet.

Changing a WAN connection can cut the site off from the internet, and with
it your own access to a remote controller. Use `set --dry-run` first.

This kind is served by the controller's internal API.

## Commands

- [`unifi internet create`](#unifi-internet-create): Create an internet connection
- [`unifi internet delete`](#unifi-internet-delete): Delete one or more internet connections
- [`unifi internet describe`](#unifi-internet-describe): Show every field of one internet connection
- [`unifi internet edit`](#unifi-internet-edit): Edit an internet connection in your editor
- [`unifi internet get`](#unifi-internet-get): List the internet connections, or show one
- [`unifi internet set`](#unifi-internet-set): Change fields of an internet connection

## unifi internet create

Create an internet connection.

**Usage**

```text
unifi internet create <name> [flags]
```

Create an internet connection from flags, from a file, or from both.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list.
`-f` reads a manifest or a bare spec (`-f -` reads standard input); flags
are applied on top of it. With a manifest that carries metadata.name, the
name argument can be left out.

The quickest way to a valid spec is an existing object:
`unifi internet get <name> --output yaml`.

**Examples**

```sh
unifi internet create "LTE Backup" --type dhcp
unifi internet create "LTE Backup" --filename internet-connections.yaml
unifi internet create "LTE Backup" -f - < spec.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--dns <string>` | primary DNS server |
| `--dns2 <string>` | secondary DNS server |
| `--enabled` | whether the connection is used; turn it off with --enabled=false |
| `-f`, `--filename <file>` | read the object from a manifest or spec file; - reads standard input |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--load-balance <string>` | role among several connections, such as failover-only, weighted |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--type <string>` | how the connection gets its address, such as dhcp, static, pppoe |
| `-y`, `--yes` | do not ask for confirmation |

## unifi internet delete

Delete one or more internet connections.

**Usage**

```text
unifi internet delete <name>... [flags]
```

**Aliases:** `rm`

Delete one or more internet connections after confirmation.

Every name is checked before anything is deleted, so a typo deletes
nothing. Pass `--yes` to skip the confirmation, as scripts must.
When several objects share a name, `--id` picks the one to delete.

**Examples**

```sh
unifi internet delete "LTE Backup"
unifi internet delete "LTE Backup" --yes
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi internet describe

Show every field of one internet connection.

**Usage**

```text
unifi internet describe <name> [flags]
```

Show every field of one internet connection.

The kinds people look at most are laid out in words, with references
shown by name; the others list their fields under the paths that
`unifi internet set <name> --set <path>=<value>` takes. `--output yaml` always
prints the complete object as the controller spells it.

Secrets such as passphrases and keys read `<redacted>`. `--show-secrets`
prints them in `--output yaml` and `--output json`, never in the text view.
When several objects share the name, `--id` picks one.

**Examples**

```sh
unifi internet describe "LTE Backup"
unifi internet describe "LTE Backup" --output json
unifi internet describe --id <id>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |

## unifi internet edit

Edit an internet connection in your editor.

**Usage**

```text
unifi internet edit <name> [flags]
```

Open an internet connection as a YAML manifest in your editor and apply it on save.

The editor is taken from $VISUAL, then $EDITOR, then `vi`. What you save
becomes the object's new state: removing a field removes it. Closing
without changes, or emptying the file, cancels the edit.

Secrets such as passphrases and keys are shown as `<redacted>`. Leave that
as it is to keep a secret, or type a new value over it to change it.

When the result is not a valid manifest or the controller rejects it,
your edits are kept in a file whose path is printed, so nothing is lost.

**Examples**

```sh
unifi internet edit "LTE Backup"
unifi internet edit "LTE Backup"   # with EDITOR="code --wait"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi internet get

List the internet connections, or show one.

**Usage**

```text
unifi internet get [name] [flags]
```

**Aliases:** `list`, `ls`

List the internet connections of the site, or show the one named by the argument.

`--output wide` adds columns and the object IDs. `--output yaml` and
`--output json` print manifests that `unifi apply -f -` accepts unchanged.

`--show-secrets` keeps passphrases, keys and other secrets in `--output yaml`
and `--output json`; without it they read `<redacted>`, which `unifi apply`
understands as "keep the current value". Tables never show secrets.

`--filter` takes comma-separated terms such as `enabled=true,name~guest` or a
bare word that matches any text field. Fields are the object's own, as shown
by `--output yaml`, plus `name` and `id`. `--sort` takes a column: name, type, group, dns, load-balance,
or any field path.

**Examples**

```sh
unifi internet get
unifi internet get --output wide
unifi internet get "LTE Backup" --output yaml
unifi internet get --filter 'wan_type=pppoe'
unifi internet get --output yaml > internet-connections.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--filter <string>` | filter expression, such as 'enabled=true,name~guest' |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--reverse` | reverse the sort order |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |
| `--sort <string>` | sort by a column or field path: name, type, group, dns, load-balance |

## unifi internet set

Change fields of an internet connection.

**Usage**

```text
unifi internet set <name> [flags]
```

Change fields of an internet connection and show what changed.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list
(a list replaces the whole field). `--unset path` removes a field.
`--dry-run` shows the change without making it.

Find the field paths with `unifi internet get <name> --output yaml`.

**Examples**

```sh
unifi internet set "LTE Backup" --dns 9.9.9.9
unifi internet set "LTE Backup" --set <path>=<value> --dry-run
unifi internet set "LTE Backup" --unset <path>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--dns <string>` | primary DNS server |
| `--dns2 <string>` | secondary DNS server |
| `--dry-run` | show what would change without changing it |
| `--enabled` | whether the connection is used; turn it off with --enabled=false |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--load-balance <string>` | role among several connections, such as failover-only, weighted |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--type <string>` | how the connection gets its address, such as dhcp, static, pppoe |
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
