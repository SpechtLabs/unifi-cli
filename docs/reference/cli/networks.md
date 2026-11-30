---
title: unifi networks
---

Manage networks and VLANs.

**Aliases:** `network`, `vlans`, `vlan`

Manage the site's networks: the LANs and VLANs with their subnet, DHCP
server and isolation settings, as found under Settings \> Networks.

A network is the layer-3 side of a VLAN. WiFi broadcasts (`unifi wifi`),
switch port profiles (`unifi port-profiles`) and firewall zones
(`unifi firewall zones`) refer to networks, so create the network first.

This kind is served by the official Network API.

## Commands

- [`unifi networks create`](#unifi-networks-create): Create a network
- [`unifi networks delete`](#unifi-networks-delete): Delete one or more networks
- [`unifi networks describe`](#unifi-networks-describe): Show every field of one network
- [`unifi networks disable`](#unifi-networks-disable): Disable a network
- [`unifi networks edit`](#unifi-networks-edit): Edit a network in your editor
- [`unifi networks enable`](#unifi-networks-enable): Enable a network
- [`unifi networks get`](#unifi-networks-get): List the networks, or show one
- [`unifi networks set`](#unifi-networks-set): Change fields of a network

## unifi networks create

Create a network.

**Usage**

```text
unifi networks create <name> [flags]
```

Create a network from flags, from a file, or from both.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list.
`-f` reads a manifest or a bare spec (`-f -` reads standard input); flags
are applied on top of it. With a manifest that carries metadata.name, the
name argument can be left out.

The quickest way to a valid spec is an existing object:
`unifi networks get <name> --output yaml`.

**Examples**

```sh
unifi networks create IoT --vlan 20 --subnet 192.168.20.1/24
unifi networks create IoT --filename networks.yaml
unifi networks create IoT -f - < spec.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--enabled` | whether the network is enabled; turn it off with --enabled=false |
| `-f`, `--filename <file>` | read the object from a manifest or spec file; - reads standard input |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--gateway <string>` | IPv4 address of the gateway inside the subnet |
| `--internet` | whether the network may reach the internet; turn it off with --internet=false |
| `--isolated` | whether the network is isolated from the other networks; turn it off with --isolated=false |
| `--management <string>` | who manages the network: GATEWAY, SWITCH, UNMANAGED |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--subnet <string>` | gateway address and prefix length in CIDR notation, such as 192.168.20.1/24 |
| `--vlan <int>` | VLAN ID (1 to 4094) |
| `-y`, `--yes` | do not ask for confirmation |

## unifi networks delete

Delete one or more networks.

**Usage**

```text
unifi networks delete <name>... [flags]
```

**Aliases:** `rm`

Delete one or more networks after confirmation.

Every name is checked before anything is deleted, so a typo deletes
nothing. Pass `--yes` to skip the confirmation, as scripts must.
When several objects share a name, `--id` picks the one to delete.

**Examples**

```sh
unifi networks delete IoT
unifi networks delete IoT --yes
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi networks describe

Show every field of one network.

**Usage**

```text
unifi networks describe <name> [flags]
```

Show every field of one network.

The kinds people look at most are laid out in words, with references
shown by name; the others list their fields under the paths that
`unifi networks set <name> --set <path>=<value>` takes. `--output yaml` always
prints the complete object as the controller spells it.

Secrets such as passphrases and keys read `<redacted>`. `--show-secrets`
prints them in `--output yaml` and `--output json`, never in the text view.
When several objects share the name, `--id` picks one.

**Examples**

```sh
unifi networks describe IoT
unifi networks describe IoT --output json
unifi networks describe --id <id>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |

## unifi networks disable

Disable a network.

**Usage**

```text
unifi networks disable <name> [flags]
```

Disable a network. It is a shortcut for
`unifi networks set <name> --set enabled=false`.

**Examples**

```sh
unifi networks disable IoT
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi networks edit

Edit a network in your editor.

**Usage**

```text
unifi networks edit <name> [flags]
```

Open a network as a YAML manifest in your editor and apply it on save.

The editor is taken from $VISUAL, then $EDITOR, then `vi`. What you save
becomes the object's new state: removing a field removes it. Closing
without changes, or emptying the file, cancels the edit.

Secrets such as passphrases and keys are shown as `<redacted>`. Leave that
as it is to keep a secret, or type a new value over it to change it.

When the result is not a valid manifest or the controller rejects it,
your edits are kept in a file whose path is printed, so nothing is lost.

**Examples**

```sh
unifi networks edit IoT
unifi networks edit IoT   # with EDITOR="code --wait"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi networks enable

Enable a network.

**Usage**

```text
unifi networks enable <name> [flags]
```

Enable a network. It is a shortcut for
`unifi networks set <name> --set enabled=true`.

**Examples**

```sh
unifi networks enable IoT
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi networks get

List the networks, or show one.

**Usage**

```text
unifi networks get [name] [flags]
```

**Aliases:** `list`, `ls`

List the networks of the site, or show the one named by the argument.

`--output wide` adds columns and the object IDs. `--output yaml` and
`--output json` print manifests that `unifi apply -f -` accepts unchanged.

`--show-secrets` keeps passphrases, keys and other secrets in `--output yaml`
and `--output json`; without it they read `<redacted>`, which `unifi apply`
understands as "keep the current value". Tables never show secrets.

`--filter` takes comma-separated terms such as `enabled=true,name~guest` or a
bare word that matches any text field. Fields are the object's own, as shown
by `--output yaml`, plus `name` and `id`. `--sort` takes a column: name, vlan, management, subnet, enabled, dhcp, dhcp-range, isolation, internet, zone,
or any field path.

**Examples**

```sh
unifi networks get
unifi networks get --output wide
unifi networks get IoT --output yaml
unifi networks get --filter 'vlanId>=20'
unifi networks get --output yaml > networks.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--filter <string>` | filter expression, such as 'enabled=true,name~guest' |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--reverse` | reverse the sort order |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |
| `--sort <string>` | sort by a column or field path: name, vlan, management, subnet, enabled, dhcp, dhcp-range, isolation, internet, zone |

## unifi networks set

Change fields of a network.

**Usage**

```text
unifi networks set <name> [flags]
```

Change fields of a network and show what changed.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list
(a list replaces the whole field). `--unset path` removes a field.
`--dry-run` shows the change without making it.

Find the field paths with `unifi networks get <name> --output yaml`.

**Examples**

```sh
unifi networks set IoT --vlan 21
unifi networks set IoT --set <path>=<value> --dry-run
unifi networks set IoT --unset <path>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--dry-run` | show what would change without changing it |
| `--enabled` | whether the network is enabled; turn it off with --enabled=false |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--gateway <string>` | IPv4 address of the gateway inside the subnet |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--internet` | whether the network may reach the internet; turn it off with --internet=false |
| `--isolated` | whether the network is isolated from the other networks; turn it off with --isolated=false |
| `--management <string>` | who manages the network: GATEWAY, SWITCH, UNMANAGED |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--subnet <string>` | gateway address and prefix length in CIDR notation, such as 192.168.20.1/24 |
| `--unset <path>` | remove a field by its path, repeatable |
| `--vlan <int>` | VLAN ID (1 to 4094) |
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
