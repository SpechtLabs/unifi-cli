---
title: unifi vouchers
---

Manage hotspot vouchers.

**Aliases:** `voucher`

Manage hotspot vouchers: the codes guests enter in the captive portal to
get online for a limited time.

The controller generates the code when a voucher is created; `get` shows
it. Vouchers cannot be changed after creation by the controller, so `set`
and `edit` are of little use here: delete the voucher and create a new one.

This kind is served by the official Network API.

## Commands

- [`unifi vouchers create`](#unifi-vouchers-create): Create a voucher
- [`unifi vouchers delete`](#unifi-vouchers-delete): Delete one or more vouchers
- [`unifi vouchers describe`](#unifi-vouchers-describe): Show every field of one voucher
- [`unifi vouchers edit`](#unifi-vouchers-edit): Edit a voucher in your editor
- [`unifi vouchers get`](#unifi-vouchers-get): List the vouchers, or show one
- [`unifi vouchers set`](#unifi-vouchers-set): Change fields of a voucher

## unifi vouchers create

Create a voucher.

**Usage**

```text
unifi vouchers create <name> [flags]
```

Create a voucher from flags, from a file, or from both.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list.
`-f` reads a manifest or a bare spec (`-f -` reads standard input); flags
are applied on top of it. With a manifest that carries metadata.name, the
name argument can be left out.

The quickest way to a valid spec is an existing object:
`unifi vouchers get <name> --output yaml`.

**Examples**

```sh
unifi vouchers create Babysitter --minutes 480 --guests 1
unifi vouchers create Babysitter --filename vouchers.yaml
unifi vouchers create Babysitter -f - < spec.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `-f`, `--filename <file>` | read the object from a manifest or spec file; - reads standard input |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--guests <int>` | how many guests may use the voucher (1 or more) |
| `--minutes <int>` | how long the voucher grants access once activated (1 or more) |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vouchers delete

Delete one or more vouchers.

**Usage**

```text
unifi vouchers delete <name>... [flags]
```

**Aliases:** `rm`

Delete one or more vouchers after confirmation.

Every name is checked before anything is deleted, so a typo deletes
nothing. Pass `--yes` to skip the confirmation, as scripts must.
When several objects share a name, `--id` picks the one to delete.

**Examples**

```sh
unifi vouchers delete Babysitter
unifi vouchers delete Babysitter --yes
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vouchers describe

Show every field of one voucher.

**Usage**

```text
unifi vouchers describe <name> [flags]
```

Show every field of one voucher.

The kinds people look at most are laid out in words, with references
shown by name; the others list their fields under the paths that
`unifi vouchers set <name> --set <path>=<value>` takes. `--output yaml` always
prints the complete object as the controller spells it.

Secrets such as passphrases and keys read `<redacted>`. `--show-secrets`
prints them in `--output yaml` and `--output json`, never in the text view.
When several objects share the name, `--id` picks one.

**Examples**

```sh
unifi vouchers describe Babysitter
unifi vouchers describe Babysitter --output json
unifi vouchers describe --id <id>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |

## unifi vouchers edit

Edit a voucher in your editor.

**Usage**

```text
unifi vouchers edit <name> [flags]
```

Open a voucher as a YAML manifest in your editor and apply it on save.

The editor is taken from $VISUAL, then $EDITOR, then `vi`. What you save
becomes the object's new state: removing a field removes it. Closing
without changes, or emptying the file, cancels the edit.

Secrets such as passphrases and keys are shown as `<redacted>`. Leave that
as it is to keep a secret, or type a new value over it to change it.

When the result is not a valid manifest or the controller rejects it,
your edits are kept in a file whose path is printed, so nothing is lost.

**Examples**

```sh
unifi vouchers edit Babysitter
unifi vouchers edit Babysitter   # with EDITOR="code --wait"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi vouchers get

List the vouchers, or show one.

**Usage**

```text
unifi vouchers get [name] [flags]
```

**Aliases:** `list`, `ls`

List the vouchers of the site, or show the one named by the argument.

`--output wide` adds columns and the object IDs. `--output yaml` and
`--output json` print manifests that `unifi apply -f -` accepts unchanged.

`--show-secrets` keeps passphrases, keys and other secrets in `--output yaml`
and `--output json`; without it they read `<redacted>`, which `unifi apply`
understands as "keep the current value". Tables never show secrets.

`--filter` takes comma-separated terms such as `enabled=true,name~guest` or a
bare word that matches any text field. Fields are the object's own, as shown
by `--output yaml`, plus `name` and `id`. `--sort` takes a column: name, code, duration, guests, expired,
or any field path.

**Examples**

```sh
unifi vouchers get
unifi vouchers get --output wide
unifi vouchers get Babysitter --output yaml
unifi vouchers get --filter 'expired=false'
unifi vouchers get --output yaml > vouchers.yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--filter <string>` | filter expression, such as 'enabled=true,name~guest' |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--reverse` | reverse the sort order |
| `--show-secrets` | print secrets in yaml and json output instead of \<redacted\>; they end up in your terminal, its scrollback and any file you redirect to |
| `--sort <string>` | sort by a column or field path: name, code, duration, guests, expired |

## unifi vouchers set

Change fields of a voucher.

**Usage**

```text
unifi vouchers set <name> [flags]
```

Change fields of a voucher and show what changed.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list
(a list replaces the whole field). `--unset path` removes a field.
`--dry-run` shows the change without making it.

Find the field paths with `unifi vouchers get <name> --output yaml`.

**Examples**

```sh
unifi vouchers set Babysitter --minutes 240
unifi vouchers set Babysitter --set <path>=<value> --dry-run
unifi vouchers set Babysitter --unset <path>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--dry-run` | show what would change without changing it |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--guests <int>` | how many guests may use the voucher (1 or more) |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--minutes <int>` | how long the voucher grants access once activated (1 or more) |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--unset <path>` | remove a field by its path, repeatable |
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
