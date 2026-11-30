---
title: unifi vpn
---

Manage VPN servers, clients and site-to-site tunnels.

Manage the site's VPNs, as found under Settings \> VPN: servers that remote
users dial into, client tunnels the gateway dials out with, and
site-to-site tunnels that join two sites.

These kinds are served by the controller's internal API, whose shape can
change between UniFi Network versions.

## Commands

- [`unifi vpn clients`](#unifi-vpn-clients): Manage VPN client tunnels
- [`unifi vpn clients create`](#unifi-vpn-clients-create): Create a VPN client
- [`unifi vpn clients delete`](#unifi-vpn-clients-delete): Delete one or more VPN clients
- [`unifi vpn clients describe`](#unifi-vpn-clients-describe): Show every field of one VPN client
- [`unifi vpn clients disable`](#unifi-vpn-clients-disable): Disable a VPN client
- [`unifi vpn clients edit`](#unifi-vpn-clients-edit): Edit a VPN client in your editor
- [`unifi vpn clients enable`](#unifi-vpn-clients-enable): Enable a VPN client
- [`unifi vpn clients get`](#unifi-vpn-clients-get): List the VPN clients, or show one
- [`unifi vpn clients set`](#unifi-vpn-clients-set): Change fields of a VPN client
- [`unifi vpn servers`](#unifi-vpn-servers): Manage VPN servers
- [`unifi vpn servers create`](#unifi-vpn-servers-create): Create a VPN server
- [`unifi vpn servers delete`](#unifi-vpn-servers-delete): Delete one or more VPN servers
- [`unifi vpn servers describe`](#unifi-vpn-servers-describe): Show every field of one VPN server
- [`unifi vpn servers disable`](#unifi-vpn-servers-disable): Disable a VPN server
- [`unifi vpn servers edit`](#unifi-vpn-servers-edit): Edit a VPN server in your editor
- [`unifi vpn servers enable`](#unifi-vpn-servers-enable): Enable a VPN server
- [`unifi vpn servers get`](#unifi-vpn-servers-get): List the VPN servers, or show one
- [`unifi vpn servers set`](#unifi-vpn-servers-set): Change fields of a VPN server
- [`unifi vpn site-to-site`](#unifi-vpn-site-to-site): Manage site-to-site VPN tunnels
- [`unifi vpn site-to-site create`](#unifi-vpn-site-to-site-create): Create a site-to-site VPN
- [`unifi vpn site-to-site delete`](#unifi-vpn-site-to-site-delete): Delete one or more site-to-site VPNs
- [`unifi vpn site-to-site describe`](#unifi-vpn-site-to-site-describe): Show every field of one site-to-site VPN
- [`unifi vpn site-to-site disable`](#unifi-vpn-site-to-site-disable): Disable a site-to-site VPN
- [`unifi vpn site-to-site edit`](#unifi-vpn-site-to-site-edit): Edit a site-to-site VPN in your editor
- [`unifi vpn site-to-site enable`](#unifi-vpn-site-to-site-enable): Enable a site-to-site VPN
- [`unifi vpn site-to-site get`](#unifi-vpn-site-to-site-get): List the site-to-site VPNs, or show one
- [`unifi vpn site-to-site set`](#unifi-vpn-site-to-site-set): Change fields of a site-to-site VPN

## unifi vpn clients

Manage VPN client tunnels.

**Aliases:** `client`

Manage VPN client tunnels: connections the gateway itself dials out with,
for example to a privacy VPN provider. Traffic routes ('unifi traffic
routes') send selected traffic through them.

This kind is served by the controller's internal API.

## unifi vpn clients create

Create a VPN client.

**Usage**

```text
unifi vpn clients create <name> [flags]
```

Create a VPN client from flags, from a file, or from both.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list.
`-f` reads a manifest or a bare spec (`-f -` reads standard input); flags
are applied on top of it. With a manifest that carries metadata.name, the
name argument can be left out.

The quickest way to a valid spec is an existing object:
`unifi vpn clients get <name> --output yaml`.

**Examples**

```sh
unifi vpn clients create "Privacy VPN" --type wireguard-client
unifi vpn clients create "Privacy VPN" --filename vpn-clients.yaml
unifi vpn clients create "Privacy VPN" -f - < spec.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--enabled` | whether the tunnel is up; turn it off with --enabled=false |
| `-f`, `--filename <file>` | read the object from a manifest or spec file; - reads standard input |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--type <string>` | VPN protocol, such as wireguard-client, openvpn-client |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn clients delete

Delete one or more VPN clients.

**Usage**

```text
unifi vpn clients delete <name>... [flags]
```

**Aliases:** `rm`

Delete one or more VPN clients after confirmation.

Every name is checked before anything is deleted, so a typo deletes
nothing. Pass `--yes` to skip the confirmation, as scripts must.
When several objects share a name, `--id` picks the one to delete.

**Examples**

```sh
unifi vpn clients delete "Privacy VPN"
unifi vpn clients delete "Privacy VPN" --yes
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn clients describe

Show every field of one VPN client.

**Usage**

```text
unifi vpn clients describe <name> [flags]
```

Show every field of one VPN client.

The kinds people look at most are laid out in words, with references
shown by name; the others list their fields under the paths that
`unifi vpn clients set <name> --set <path>=<value>` takes. `--output yaml` always
prints the complete object as the controller spells it.

Secrets such as passphrases and keys read `<redacted>`. `--show-secrets`
prints them in `--output yaml` and `--output json`, never in the text view.
When several objects share the name, `--id` picks one.

**Examples**

```sh
unifi vpn clients describe "Privacy VPN"
unifi vpn clients describe "Privacy VPN" --output json
unifi vpn clients describe --id <id>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |

## unifi vpn clients disable

Disable a VPN client.

**Usage**

```text
unifi vpn clients disable <name> [flags]
```

Disable a VPN client. It is a shortcut for
`unifi vpn clients set <name> --set enabled=false`.

**Examples**

```sh
unifi vpn clients disable "Privacy VPN"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn clients edit

Edit a VPN client in your editor.

**Usage**

```text
unifi vpn clients edit <name> [flags]
```

Open a VPN client as a YAML manifest in your editor and apply it on save.

The editor is taken from $VISUAL, then $EDITOR, then `vi`. What you save
becomes the object's new state: removing a field removes it. Closing
without changes, or emptying the file, cancels the edit.

Secrets such as passphrases and keys are shown as `<redacted>`. Leave that
as it is to keep a secret, or type a new value over it to change it.

When the result is not a valid manifest or the controller rejects it,
your edits are kept in a file whose path is printed, so nothing is lost.

**Examples**

```sh
unifi vpn clients edit "Privacy VPN"
unifi vpn clients edit "Privacy VPN"   # with EDITOR="code --wait"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn clients enable

Enable a VPN client.

**Usage**

```text
unifi vpn clients enable <name> [flags]
```

Enable a VPN client. It is a shortcut for
`unifi vpn clients set <name> --set enabled=true`.

**Examples**

```sh
unifi vpn clients enable "Privacy VPN"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn clients get

List the VPN clients, or show one.

**Usage**

```text
unifi vpn clients get [name] [flags]
```

**Aliases:** `list`, `ls`

List the VPN clients of the site, or show the one named by the argument.

`--output wide` adds columns and the object IDs. `--output yaml` and
`--output json` print manifests that `unifi apply -f -` accepts unchanged.

`--show-secrets` keeps passphrases, keys and other secrets in `--output yaml`
and `--output json`; without it they read `<redacted>`, which `unifi apply`
understands as "keep the current value". Tables never show secrets.

`--filter` takes comma-separated terms such as `enabled=true,name~guest` or a
bare word that matches any text field. Fields are the object's own, as shown
by `--output yaml`, plus `name` and `id`. `--sort` takes a column: name, type, enabled,
or any field path.

**Examples**

```sh
unifi vpn clients get
unifi vpn clients get --output wide
unifi vpn clients get "Privacy VPN" --output yaml
unifi vpn clients get --filter 'Privacy VPN'
unifi vpn clients get --output yaml > vpn-clients.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--filter <string>` | filter expression, such as 'enabled=true,name~guest' |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--reverse` | reverse the sort order |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |
| `--sort <string>` | sort by a column or field path: name, type, enabled |

## unifi vpn clients set

Change fields of a VPN client.

**Usage**

```text
unifi vpn clients set <name> [flags]
```

Change fields of a VPN client and show what changed.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list
(a list replaces the whole field). `--unset path` removes a field.
`--dry-run` shows the change without making it.

Find the field paths with `unifi vpn clients get <name> --output yaml`.

**Examples**

```sh
unifi vpn clients set "Privacy VPN" --enabled=false
unifi vpn clients set "Privacy VPN" --set <path>=<value> --dry-run
unifi vpn clients set "Privacy VPN" --unset <path>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--dry-run` | show what would change without changing it |
| `--enabled` | whether the tunnel is up; turn it off with --enabled=false |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--type <string>` | VPN protocol, such as wireguard-client, openvpn-client |
| `--unset <path>` | clear a field by its path, repeatable: the controller's internal API keeps the key and stores an empty value |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn servers

Manage VPN servers.

**Aliases:** `server`

Manage VPN servers: WireGuard, OpenVPN and L2TP servers that remote users
connect to, each with its own client subnet and listening port.

Keys and user credentials are never passed as flags; set them with `edit`,
or from a manifest with `unifi apply`.

This kind is served by the controller's internal API.

## unifi vpn servers create

Create a VPN server.

**Usage**

```text
unifi vpn servers create <name> [flags]
```

Create a VPN server from flags, from a file, or from both.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list.
`-f` reads a manifest or a bare spec (`-f -` reads standard input); flags
are applied on top of it. With a manifest that carries metadata.name, the
name argument can be left out.

The quickest way to a valid spec is an existing object:
`unifi vpn servers get <name> --output yaml`.

**Examples**

```sh
unifi vpn servers create WireGuard --type wireguard-server --subnet 192.168.60.1/24 --port 51820
unifi vpn servers create WireGuard --filename vpn-servers.yaml
unifi vpn servers create WireGuard -f - < spec.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--enabled` | whether the server is running; turn it off with --enabled=false |
| `-f`, `--filename <file>` | read the object from a manifest or spec file; - reads standard input |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--port <int>` | port the server listens on (1 to 65535) |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--subnet <string>` | gateway address and prefix of the client subnet, such as 192.168.60.1/24 |
| `--type <string>` | VPN protocol, such as wireguard-server, openvpn-server, l2tp-server |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn servers delete

Delete one or more VPN servers.

**Usage**

```text
unifi vpn servers delete <name>... [flags]
```

**Aliases:** `rm`

Delete one or more VPN servers after confirmation.

Every name is checked before anything is deleted, so a typo deletes
nothing. Pass `--yes` to skip the confirmation, as scripts must.
When several objects share a name, `--id` picks the one to delete.

**Examples**

```sh
unifi vpn servers delete WireGuard
unifi vpn servers delete WireGuard --yes
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn servers describe

Show every field of one VPN server.

**Usage**

```text
unifi vpn servers describe <name> [flags]
```

Show every field of one VPN server.

The kinds people look at most are laid out in words, with references
shown by name; the others list their fields under the paths that
`unifi vpn servers set <name> --set <path>=<value>` takes. `--output yaml` always
prints the complete object as the controller spells it.

Secrets such as passphrases and keys read `<redacted>`. `--show-secrets`
prints them in `--output yaml` and `--output json`, never in the text view.
When several objects share the name, `--id` picks one.

**Examples**

```sh
unifi vpn servers describe WireGuard
unifi vpn servers describe WireGuard --output json
unifi vpn servers describe --id <id>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |

## unifi vpn servers disable

Disable a VPN server.

**Usage**

```text
unifi vpn servers disable <name> [flags]
```

Disable a VPN server. It is a shortcut for
`unifi vpn servers set <name> --set enabled=false`.

**Examples**

```sh
unifi vpn servers disable WireGuard
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn servers edit

Edit a VPN server in your editor.

**Usage**

```text
unifi vpn servers edit <name> [flags]
```

Open a VPN server as a YAML manifest in your editor and apply it on save.

The editor is taken from $VISUAL, then $EDITOR, then `vi`. What you save
becomes the object's new state: removing a field removes it. Closing
without changes, or emptying the file, cancels the edit.

Secrets such as passphrases and keys are shown as `<redacted>`. Leave that
as it is to keep a secret, or type a new value over it to change it.

When the result is not a valid manifest or the controller rejects it,
your edits are kept in a file whose path is printed, so nothing is lost.

**Examples**

```sh
unifi vpn servers edit WireGuard
unifi vpn servers edit WireGuard   # with EDITOR="code --wait"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn servers enable

Enable a VPN server.

**Usage**

```text
unifi vpn servers enable <name> [flags]
```

Enable a VPN server. It is a shortcut for
`unifi vpn servers set <name> --set enabled=true`.

**Examples**

```sh
unifi vpn servers enable WireGuard
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn servers get

List the VPN servers, or show one.

**Usage**

```text
unifi vpn servers get [name] [flags]
```

**Aliases:** `list`, `ls`

List the VPN servers of the site, or show the one named by the argument.

`--output wide` adds columns and the object IDs. `--output yaml` and
`--output json` print manifests that `unifi apply -f -` accepts unchanged.

`--show-secrets` keeps passphrases, keys and other secrets in `--output yaml`
and `--output json`; without it they read `<redacted>`, which `unifi apply`
understands as "keep the current value". Tables never show secrets.

`--filter` takes comma-separated terms such as `enabled=true,name~guest` or a
bare word that matches any text field. Fields are the object's own, as shown
by `--output yaml`, plus `name` and `id`. `--sort` takes a column: name, type, subnet, port, enabled,
or any field path.

**Examples**

```sh
unifi vpn servers get
unifi vpn servers get --output wide
unifi vpn servers get WireGuard --output yaml
unifi vpn servers get --filter 'vpn_type=wireguard-server'
unifi vpn servers get --output yaml > vpn-servers.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--filter <string>` | filter expression, such as 'enabled=true,name~guest' |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--reverse` | reverse the sort order |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |
| `--sort <string>` | sort by a column or field path: name, type, subnet, port, enabled |

## unifi vpn servers set

Change fields of a VPN server.

**Usage**

```text
unifi vpn servers set <name> [flags]
```

Change fields of a VPN server and show what changed.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list
(a list replaces the whole field). `--unset path` removes a field.
`--dry-run` shows the change without making it.

Find the field paths with `unifi vpn servers get <name> --output yaml`.

**Examples**

```sh
unifi vpn servers set WireGuard --port 51821
unifi vpn servers set WireGuard --set <path>=<value> --dry-run
unifi vpn servers set WireGuard --unset <path>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--dry-run` | show what would change without changing it |
| `--enabled` | whether the server is running; turn it off with --enabled=false |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--port <int>` | port the server listens on (1 to 65535) |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--subnet <string>` | gateway address and prefix of the client subnet, such as 192.168.60.1/24 |
| `--type <string>` | VPN protocol, such as wireguard-server, openvpn-server, l2tp-server |
| `--unset <path>` | clear a field by its path, repeatable: the controller's internal API keeps the key and stores an empty value |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn site-to-site

Manage site-to-site VPN tunnels.

**Aliases:** `s2s`, `site-vpn`

Manage site-to-site VPN tunnels: IPsec or OpenVPN tunnels that join this
site's networks with those of another site.

Pre-shared keys are never passed as flags; set them with `edit`, or from a
manifest with `unifi apply`.

This kind is served by the controller's internal API.

## unifi vpn site-to-site create

Create a site-to-site VPN.

**Usage**

```text
unifi vpn site-to-site create <name> [flags]
```

Create a site-to-site VPN from flags, from a file, or from both.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list.
`-f` reads a manifest or a bare spec (`-f -` reads standard input); flags
are applied on top of it. With a manifest that carries metadata.name, the
name argument can be left out.

The quickest way to a valid spec is an existing object:
`unifi vpn site-to-site get <name> --output yaml`.

**Examples**

```sh
unifi vpn site-to-site create "Lake House" --type ipsec-vpn --peer 198.51.100.23
unifi vpn site-to-site create "Lake House" --filename site-to-site-vpns.yaml
unifi vpn site-to-site create "Lake House" -f - < spec.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--enabled` | whether the tunnel is up; turn it off with --enabled=false |
| `-f`, `--filename <file>` | read the object from a manifest or spec file; - reads standard input |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--peer <string>` | public address of the remote site |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--type <string>` | VPN protocol, such as ipsec-vpn, openvpn-vpn |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn site-to-site delete

Delete one or more site-to-site VPNs.

**Usage**

```text
unifi vpn site-to-site delete <name>... [flags]
```

**Aliases:** `rm`

Delete one or more site-to-site VPNs after confirmation.

Every name is checked before anything is deleted, so a typo deletes
nothing. Pass `--yes` to skip the confirmation, as scripts must.
When several objects share a name, `--id` picks the one to delete.

**Examples**

```sh
unifi vpn site-to-site delete "Lake House"
unifi vpn site-to-site delete "Lake House" --yes
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn site-to-site describe

Show every field of one site-to-site VPN.

**Usage**

```text
unifi vpn site-to-site describe <name> [flags]
```

Show every field of one site-to-site VPN.

The kinds people look at most are laid out in words, with references
shown by name; the others list their fields under the paths that
`unifi vpn site-to-site set <name> --set <path>=<value>` takes. `--output yaml` always
prints the complete object as the controller spells it.

Secrets such as passphrases and keys read `<redacted>`. `--show-secrets`
prints them in `--output yaml` and `--output json`, never in the text view.
When several objects share the name, `--id` picks one.

**Examples**

```sh
unifi vpn site-to-site describe "Lake House"
unifi vpn site-to-site describe "Lake House" --output json
unifi vpn site-to-site describe --id <id>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |

## unifi vpn site-to-site disable

Disable a site-to-site VPN.

**Usage**

```text
unifi vpn site-to-site disable <name> [flags]
```

Disable a site-to-site VPN. It is a shortcut for
`unifi vpn site-to-site set <name> --set enabled=false`.

**Examples**

```sh
unifi vpn site-to-site disable "Lake House"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn site-to-site edit

Edit a site-to-site VPN in your editor.

**Usage**

```text
unifi vpn site-to-site edit <name> [flags]
```

Open a site-to-site VPN as a YAML manifest in your editor and apply it on save.

The editor is taken from $VISUAL, then $EDITOR, then `vi`. What you save
becomes the object's new state: removing a field removes it. Closing
without changes, or emptying the file, cancels the edit.

Secrets such as passphrases and keys are shown as `<redacted>`. Leave that
as it is to keep a secret, or type a new value over it to change it.

When the result is not a valid manifest or the controller rejects it,
your edits are kept in a file whose path is printed, so nothing is lost.

**Examples**

```sh
unifi vpn site-to-site edit "Lake House"
unifi vpn site-to-site edit "Lake House"   # with EDITOR="code --wait"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn site-to-site enable

Enable a site-to-site VPN.

**Usage**

```text
unifi vpn site-to-site enable <name> [flags]
```

Enable a site-to-site VPN. It is a shortcut for
`unifi vpn site-to-site set <name> --set enabled=true`.

**Examples**

```sh
unifi vpn site-to-site enable "Lake House"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vpn site-to-site get

List the site-to-site VPNs, or show one.

**Usage**

```text
unifi vpn site-to-site get [name] [flags]
```

**Aliases:** `list`, `ls`

List the site-to-site VPNs of the site, or show the one named by the argument.

`--output wide` adds columns and the object IDs. `--output yaml` and
`--output json` print manifests that `unifi apply -f -` accepts unchanged.

`--show-secrets` keeps passphrases, keys and other secrets in `--output yaml`
and `--output json`; without it they read `<redacted>`, which `unifi apply`
understands as "keep the current value". Tables never show secrets.

`--filter` takes comma-separated terms such as `enabled=true,name~guest` or a
bare word that matches any text field. Fields are the object's own, as shown
by `--output yaml`, plus `name` and `id`. `--sort` takes a column: name, type, peer, enabled,
or any field path.

**Examples**

```sh
unifi vpn site-to-site get
unifi vpn site-to-site get --output wide
unifi vpn site-to-site get "Lake House" --output yaml
unifi vpn site-to-site get --filter 'Lake House'
unifi vpn site-to-site get --output yaml > site-to-site-vpns.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--filter <string>` | filter expression, such as 'enabled=true,name~guest' |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--reverse` | reverse the sort order |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |
| `--sort <string>` | sort by a column or field path: name, type, peer, enabled |

## unifi vpn site-to-site set

Change fields of a site-to-site VPN.

**Usage**

```text
unifi vpn site-to-site set <name> [flags]
```

Change fields of a site-to-site VPN and show what changed.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list
(a list replaces the whole field). `--unset path` removes a field.
`--dry-run` shows the change without making it.

Find the field paths with `unifi vpn site-to-site get <name> --output yaml`.

**Examples**

```sh
unifi vpn site-to-site set "Lake House" --peer 198.51.100.24
unifi vpn site-to-site set "Lake House" --set <path>=<value> --dry-run
unifi vpn site-to-site set "Lake House" --unset <path>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--dry-run` | show what would change without changing it |
| `--enabled` | whether the tunnel is up; turn it off with --enabled=false |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--peer <string>` | public address of the remote site |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--type <string>` | VPN protocol, such as ipsec-vpn, openvpn-vpn |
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
