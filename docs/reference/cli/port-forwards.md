---
title: unifi port-forwards
---

Manage port forwarding rules.

**Aliases:** `pf`, `port-forward`

Manage port forwards: rules that hand connections arriving on a WAN port to
a device inside the network, as found under Settings \> Routing.

Ports are text, because the controller accepts ranges such as 8000-8010.

This kind is served by the controller's internal API.

## Commands

- [`unifi port-forwards create`](#unifi-port-forwards-create): Create a port forward
- [`unifi port-forwards delete`](#unifi-port-forwards-delete): Delete one or more port forwards
- [`unifi port-forwards describe`](#unifi-port-forwards-describe): Show every field of one port forward
- [`unifi port-forwards disable`](#unifi-port-forwards-disable): Disable a port forward
- [`unifi port-forwards edit`](#unifi-port-forwards-edit): Edit a port forward in your editor
- [`unifi port-forwards enable`](#unifi-port-forwards-enable): Enable a port forward
- [`unifi port-forwards get`](#unifi-port-forwards-get): List the port forwards, or show one
- [`unifi port-forwards set`](#unifi-port-forwards-set): Change fields of a port forward

## unifi port-forwards create

Create a port forward.

**Usage**

```text
unifi port-forwards create <name> [flags]
```

Create a port forward from flags, from a file, or from both.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list.
`-f` reads a manifest or a bare spec (`-f -` reads standard input); flags
are applied on top of it. With a manifest that carries metadata.name, the
name argument can be left out.

The quickest way to a valid spec is an existing object:
`unifi port-forwards get <name> --output yaml`.

**Examples**

```sh
unifi port-forwards create Minecraft --protocol tcp_udp --port 25565 --to 192.168.40.30 --to-port 25565
unifi port-forwards create Minecraft --filename port-forwards.yaml
unifi port-forwards create Minecraft -f - < spec.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--enabled` | whether the rule is active; turn it off with --enabled=false |
| `-f`, `--filename <file>` | read the object from a manifest or spec file; - reads standard input |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--port <string>` | WAN port or port range |
| `--protocol <string>` | protocol to forward: tcp, udp, tcp\_udp |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--source <string>` | allowed source address, or any |
| `--to <string>` | address of the device that receives the traffic |
| `--to-port <string>` | port on the receiving device |
| `-y`, `--yes` | do not ask for confirmation |

## unifi port-forwards delete

Delete one or more port forwards.

**Usage**

```text
unifi port-forwards delete <name>... [flags]
```

**Aliases:** `rm`

Delete one or more port forwards after confirmation.

Every name is checked before anything is deleted, so a typo deletes
nothing. Pass `--yes` to skip the confirmation, as scripts must.
When several objects share a name, `--id` picks the one to delete.

**Examples**

```sh
unifi port-forwards delete Minecraft
unifi port-forwards delete Minecraft --yes
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi port-forwards describe

Show every field of one port forward.

**Usage**

```text
unifi port-forwards describe <name> [flags]
```

Show every field of one port forward.

The kinds people look at most are laid out in words, with references
shown by name; the others list their fields under the paths that
`unifi port-forwards set <name> --set <path>=<value>` takes. `--output yaml` always
prints the complete object as the controller spells it.

Secrets such as passphrases and keys read `<redacted>`. `--show-secrets`
prints them in `--output yaml` and `--output json`, never in the text view.
When several objects share the name, `--id` picks one.

**Examples**

```sh
unifi port-forwards describe Minecraft
unifi port-forwards describe Minecraft --output json
unifi port-forwards describe --id <id>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |

## unifi port-forwards disable

Disable a port forward.

**Usage**

```text
unifi port-forwards disable <name> [flags]
```

Disable a port forward. It is a shortcut for
`unifi port-forwards set <name> --set enabled=false`.

**Examples**

```sh
unifi port-forwards disable Minecraft
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi port-forwards edit

Edit a port forward in your editor.

**Usage**

```text
unifi port-forwards edit <name> [flags]
```

Open a port forward as a YAML manifest in your editor and apply it on save.

The editor is taken from $VISUAL, then $EDITOR, then `vi`. What you save
becomes the object's new state: removing a field removes it. Closing
without changes, or emptying the file, cancels the edit.

Secrets such as passphrases and keys are shown as `<redacted>`. Leave that
as it is to keep a secret, or type a new value over it to change it.

When the result is not a valid manifest or the controller rejects it,
your edits are kept in a file whose path is printed, so nothing is lost.

**Examples**

```sh
unifi port-forwards edit Minecraft
unifi port-forwards edit Minecraft   # with EDITOR="code --wait"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi port-forwards enable

Enable a port forward.

**Usage**

```text
unifi port-forwards enable <name> [flags]
```

Enable a port forward. It is a shortcut for
`unifi port-forwards set <name> --set enabled=true`.

**Examples**

```sh
unifi port-forwards enable Minecraft
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi port-forwards get

List the port forwards, or show one.

**Usage**

```text
unifi port-forwards get [name] [flags]
```

**Aliases:** `list`, `ls`

List the port forwards of the site, or show the one named by the argument.

`--output wide` adds columns and the object IDs. `--output yaml` and
`--output json` print manifests that `unifi apply -f -` accepts unchanged.

`--show-secrets` keeps passphrases, keys and other secrets in `--output yaml`
and `--output json`; without it they read `<redacted>`, which `unifi apply`
understands as "keep the current value". Tables never show secrets.

`--filter` takes comma-separated terms such as `enabled=true,name~guest` or a
bare word that matches any text field. Fields are the object's own, as shown
by `--output yaml`, plus `name` and `id`. `--sort` takes a column: name, protocol, wan-port, forward-to, port, enabled,
or any field path.

**Examples**

```sh
unifi port-forwards get
unifi port-forwards get --output wide
unifi port-forwards get Minecraft --output yaml
unifi port-forwards get --filter 'enabled=false'
unifi port-forwards get --output yaml > port-forwards.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--filter <string>` | filter expression, such as 'enabled=true,name~guest' |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--reverse` | reverse the sort order |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |
| `--sort <string>` | sort by a column or field path: name, protocol, wan-port, forward-to, port, enabled |

## unifi port-forwards set

Change fields of a port forward.

**Usage**

```text
unifi port-forwards set <name> [flags]
```

Change fields of a port forward and show what changed.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list
(a list replaces the whole field). `--unset path` removes a field.
`--dry-run` shows the change without making it.

Find the field paths with `unifi port-forwards get <name> --output yaml`.

**Examples**

```sh
unifi port-forwards set Minecraft --to 192.168.40.31
unifi port-forwards set Minecraft --set <path>=<value> --dry-run
unifi port-forwards set Minecraft --unset <path>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--dry-run` | show what would change without changing it |
| `--enabled` | whether the rule is active; turn it off with --enabled=false |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--port <string>` | WAN port or port range |
| `--protocol <string>` | protocol to forward: tcp, udp, tcp\_udp |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--source <string>` | allowed source address, or any |
| `--to <string>` | address of the device that receives the traffic |
| `--to-port <string>` | port on the receiving device |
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
