---
title: unifi login
---

Sign in to a UniFi console and create a context for it.

**Usage**

```text
unifi login [flags]
```

Sign in to a UniFi console and create a context for it.

Run without flags on a terminal, `unifi login` walks you through it: it
explains how to create an API key, checks the key, lets you pick the console
and the default site, and stores the key in your OS keychain (or, on machines
without one, in a credentials file only you can read). The key is never
written to the configuration file.

There are three ways to sign in:

```text
Cloud (default)  A Site Manager API key, created at https://unifi.ui.com under
                 Settings → API Keys. Reaches every console of your UI account
                 through the cloud, from anywhere.
--local          An API key created on one console (Settings → Control Plane →
                 Integrations). Talks to the console directly on your network.
--sso            EXPERIMENTAL. Your UI account's e-mail, password and one-time
                 code. Creates a Site Manager API key for you and continues as
                 the cloud sign-in. The key is named after this machine and
                 valid for --key-expiration (one year by default). Sign-in and
                 key creation both use undocumented endpoints of the UI account
                 service and may stop working; the password is never stored.
```

Scripts and agents sign in without a terminal by passing everything as flags.
The API key is read from --api-key-stdin, from the UNIFI\_API\_KEY environment
variable or from --api-key, in that order of preference: command-line
arguments are visible to other users of the machine.

**Examples**

```sh
# Interactive sign-in through unifi.ui.com
unifi login

# A console on the local network with its factory certificate
unifi login --local --address https://192.168.1.1 --insecure-skip-tls-verify

# Non-interactive: key on standard input, console and site as flags
unifi login --api-key-stdin --console "Dream Machine" --site Default --name home < key.txt

# One context per console of the account
UNIFI_API_KEY=... unifi login --all-consoles

# Experimental: sign in with e-mail and password
unifi login --sso --username me@example.com

# Experimental, non-interactive, with a key that expires after three months
unifi login --sso --username me@example.com --password-stdin \
  --one-time-code 123456 --key-expiration 3m < password.txt
```

**Flags**

| Flag | Description |
| --- | --- |
| `--address <string>` | address of the local controller, such as <https://unifi.local> |
| `--all-consoles` | create one context for every console of the account |
| `--api-key <string>` | API key (prefer --api-key-stdin or UNIFI\_API\_KEY) |
| `--api-key-stdin` | read the API key from standard input |
| `--ca-file <string>` | PEM file with the self-signed certificate of a controller, or its authority (not for unifi.ui.com) |
| `--console <string>` | console to sign in to, by name or ID |
| `--insecure-skip-tls-verify` | do not verify the TLS certificate of a controller that uses a self-signed one (not for unifi.ui.com) |
| `--key-expiration <string>` | how long the API key created by --sso stays valid: 1m, 3m, 6m, 1y, 3y, never (default `1y`) |
| `--local` | sign in to one controller on the local network |
| `--name <string>` | name of the context to create or replace (default: derived from the console) |
| `--no-browser` | do not offer to open the API keys page in the browser |
| `--no-switch` | keep the current context instead of switching to the new one |
| `--one-time-code <string>` | current code of the authenticator app, for --sso |
| `--password-stdin` | read the UI account's password from standard input, for --sso |
| `-s`, `--site <string>` | default site of the new context; without it, a terminal sign-in asks when the console has several |
| `--sso` | EXPERIMENTAL: sign in with the UI account's e-mail and password |
| `--username <string>` | e-mail address of the UI account, for --sso |

## Global flags

These flags are accepted by every command.

| Flag | Description |
| --- | --- |
| `--color-scheme <string>` | color scheme: auto, dark or light |
| `--context <string>` | context to use instead of the current one |
| `-o`, `--output <string>` | output format: text, wide, json, yaml |
| `-s`, `--site <string>` | site to act on instead of the context's default site |
| `--theme <string>` | theme to render with instead of the configured one |
