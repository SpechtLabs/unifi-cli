---
title: unifi buckle
---

Serve UniFi sites to a Buckle server as a plugin.

## Commands

- [`unifi buckle serve`](#unifi-buckle-serve): Connect to a Buckle server and manage the UniFi sites it assigns

## unifi buckle serve

Connect to a Buckle server and manage the UniFi sites it assigns.

**Usage**

```text
unifi buckle serve [flags]
```

serve connects to the Buckle server in BUCKLE\_SERVER and offers it the `unifi` driver,
until it is stopped. The server assigns the targets: each is one site of one
controller, with the address and API key in its spec, so serve reads no context
and no stored credentials of unifi-cli.

It identifies itself with the token in BUCKLE\_IDENTITY\_FILE, a Nomad workload
identity or a Kubernetes service account token, or enrolls once with the token in
BUCKLE\_TOKEN. BUCKLE\_NAME, BUCKLE\_STATE\_DIR, BUCKLE\_CA\_FILE and the other variables
of the Buckle SDK apply. It logs to standard error.

**Examples**

```sh
BUCKLE_SERVER=https://buckle.home:7700 BUCKLE_TOKEN=... unifi buckle serve
```

**Flags**

| Flag | Description |
| --- | --- |
| `--debug` | log in more detail |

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
