---
title: unifi logout
---

Sign out: remove a context and its stored API key.

**Usage**

```text
unifi logout [context] [flags]
```

Sign out of a context; without an argument, of the current one.

The context is removed from the configuration. Its account and controller
go with it when no other context uses them, and so does the account's API
key in the credential store.

The API key itself stays valid. Revoke it where you created it (unifi.ui.com →
Settings → API Keys, or the console's Settings → Control Plane →
Integrations) if it should stop working.

**Examples**

```sh
unifi logout
unifi logout lab --yes
unifi logout --all
```

**Flags**

| Flag | Description |
| --- | --- |
| `--all` | sign out of every context |
| `-y`, `--yes` | do not ask for confirmation |

## Global flags

These flags are accepted by every command.

| Flag | Description |
| --- | --- |
| `--color-scheme <string>` | color scheme: auto, dark or light |
| `--context <string>` | context to use instead of the current one |
| `-o`, `--output <string>` | output format: text, wide, json, yaml |
| `-s`, `--site <string>` | site to act on instead of the context's default site |
| `--theme <string>` | theme to render with instead of the configured one |
