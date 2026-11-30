---
title: unifi users
---

List and inspect the controller's administrators.

**Aliases:** `user`, `admins`

List and inspect the administrators who may sign in to the controller.

Administrators are read-only here: invite, change and remove them in the
UniFi console under Settings \> Admins & Users.

## Commands

- [`unifi users describe`](#unifi-users-describe): Show everything known about one administrator
- [`unifi users get`](#unifi-users-get): List administrators, or show one

## unifi users describe

Show everything known about one administrator.

**Usage**

```text
unifi users describe <user> [flags]
```

**Examples**

```sh
unifi users describe admin
unifi users describe viewer@example.net --output json
```

## unifi users get

List administrators, or show one.

**Usage**

```text
unifi users get [user] [flags]
```

**Aliases:** `list`, `ls`

List the administrators of the controller with their role and when they
last signed in. Name one by login name or e-mail address to show only
that administrator.

**Examples**

```sh
unifi users get
unifi users get --output wide
unifi users get admin --output yaml
```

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
