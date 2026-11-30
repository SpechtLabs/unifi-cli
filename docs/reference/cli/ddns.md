---
title: unifi ddns
---

Manage dynamic DNS entries.

**Aliases:** `dynamic-dns`

Manage dynamic DNS: the hostnames the gateway keeps pointed at its changing
WAN address through a DDNS provider, as found under Settings \> Internet.

An entry is named by its hostname. The provider's password is never passed
as a flag; set it with `edit`, or from a manifest with `unifi apply`.

This kind is served by the controller's internal API.

## Commands

- [`unifi ddns create`](#unifi-ddns-create): Create a dynamic DNS entry
- [`unifi ddns delete`](#unifi-ddns-delete): Delete one or more dynamic DNS entries
- [`unifi ddns describe`](#unifi-ddns-describe): Show every field of one dynamic DNS entry
- [`unifi ddns edit`](#unifi-ddns-edit): Edit a dynamic DNS entry in your editor
- [`unifi ddns get`](#unifi-ddns-get): List the dynamic DNS entries, or show one
- [`unifi ddns set`](#unifi-ddns-set): Change fields of a dynamic DNS entry

## unifi ddns create

Create a dynamic DNS entry.

**Usage**

```text
unifi ddns create <hostname> [flags]
```

Create a dynamic DNS entry from flags, from a file, or from both.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list.
`-f` reads a manifest or a bare spec (`-f -` reads standard input); flags
are applied on top of it. With a manifest that carries metadata.name, the
name argument can be left out.

The quickest way to a valid spec is an existing object:
`unifi ddns get <hostname> --output yaml`.

**Examples**

```sh
unifi ddns create home.example.net --service cloudflare --interface wan --login home.example.net
unifi ddns create home.example.net --filename dynamic-dns.yaml
unifi ddns create home.example.net -f - < spec.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `-f`, `--filename <file>` | read the object from a manifest or spec file; - reads standard input |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--interface <string>` | WAN interface whose address is published, such as wan, wan2 |
| `--login <string>` | user name at the provider |
| `--server <string>` | update server, for providers that need one |
| `--service <string>` | DDNS provider, such as cloudflare, dyndns or noip |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `-y`, `--yes` | do not ask for confirmation |

## unifi ddns delete

Delete one or more dynamic DNS entries.

**Usage**

```text
unifi ddns delete <hostname>... [flags]
```

**Aliases:** `rm`

Delete one or more dynamic DNS entries after confirmation.

Every name is checked before anything is deleted, so a typo deletes
nothing. Pass `--yes` to skip the confirmation, as scripts must.
When several objects share a name, `--id` picks the one to delete.

**Examples**

```sh
unifi ddns delete home.example.net
unifi ddns delete home.example.net --yes
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi ddns describe

Show every field of one dynamic DNS entry.

**Usage**

```text
unifi ddns describe <hostname> [flags]
```

Show every field of one dynamic DNS entry.

The kinds people look at most are laid out in words, with references
shown by name; the others list their fields under the paths that
`unifi ddns set <hostname> --set <path>=<value>` takes. `--output yaml` always
prints the complete object as the controller spells it.

Secrets such as passphrases and keys read `<redacted>`. `--show-secrets`
prints them in `--output yaml` and `--output json`, never in the text view.
When several objects share the name, `--id` picks one.

**Examples**

```sh
unifi ddns describe home.example.net
unifi ddns describe home.example.net --output json
unifi ddns describe --id <id>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |

## unifi ddns edit

Edit a dynamic DNS entry in your editor.

**Usage**

```text
unifi ddns edit <hostname> [flags]
```

Open a dynamic DNS entry as a YAML manifest in your editor and apply it on save.

The editor is taken from $VISUAL, then $EDITOR, then `vi`. What you save
becomes the object's new state: removing a field removes it. Closing
without changes, or emptying the file, cancels the edit.

Secrets such as passphrases and keys are shown as `<redacted>`. Leave that
as it is to keep a secret, or type a new value over it to change it.

When the result is not a valid manifest or the controller rejects it,
your edits are kept in a file whose path is printed, so nothing is lost.

**Examples**

```sh
unifi ddns edit home.example.net
unifi ddns edit home.example.net   # with EDITOR="code --wait"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi ddns get

List the dynamic DNS entries, or show one.

**Usage**

```text
unifi ddns get [hostname] [flags]
```

**Aliases:** `list`, `ls`

List the dynamic DNS entries of the site, or show the one named by the argument.

`--output wide` adds columns and the object IDs. `--output yaml` and
`--output json` print manifests that `unifi apply -f -` accepts unchanged.

`--show-secrets` keeps passphrases, keys and other secrets in `--output yaml`
and `--output json`; without it they read `<redacted>`, which `unifi apply`
understands as "keep the current value". Tables never show secrets.

`--filter` takes comma-separated terms such as `enabled=true,name~guest` or a
bare word that matches any text field. Fields are the object's own, as shown
by `--output yaml`, plus `name` and `id`. `--sort` takes a column: name, service, interface,
or any field path.

**Examples**

```sh
unifi ddns get
unifi ddns get --output wide
unifi ddns get home.example.net --output yaml
unifi ddns get --filter 'home.example.net'
unifi ddns get --output yaml > dynamic-dns.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--filter <string>` | filter expression, such as 'enabled=true,name~guest' |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--reverse` | reverse the sort order |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |
| `--sort <string>` | sort by a column or field path: name, service, interface |

## unifi ddns set

Change fields of a dynamic DNS entry.

**Usage**

```text
unifi ddns set <hostname> [flags]
```

Change fields of a dynamic DNS entry and show what changed.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list
(a list replaces the whole field). `--unset path` removes a field.
`--dry-run` shows the change without making it.

Find the field paths with `unifi ddns get <hostname> --output yaml`.

**Examples**

```sh
unifi ddns set home.example.net --interface wan2
unifi ddns set home.example.net --set <path>=<value> --dry-run
unifi ddns set home.example.net --unset <path>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--dry-run` | show what would change without changing it |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--interface <string>` | WAN interface whose address is published, such as wan, wan2 |
| `--login <string>` | user name at the provider |
| `--server <string>` | update server, for providers that need one |
| `--service <string>` | DDNS provider, such as cloudflare, dyndns or noip |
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
