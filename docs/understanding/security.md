---
title: Security
createTime: 2026/11/30 10:00:00
---

unifi-cli holds a credential that can reconfigure your network.
This page says where that credential lives, what the tool sends and to whom, and what you can do to limit the damage a leaked key or a careless command could cause.

## Where the API key lives

An API key is in exactly one of three places, and never in the configuration file.

| Store | When | Protection |
| --- | --- | --- |
| OS keychain | The default. macOS Keychain, the Secret Service on Linux, Windows Credential Manager. | Whatever your OS gives its keychain; one entry per account under the service name `unifi-cli`, or `unifi-cli:<path>` for a configuration file at a non-default location. |
| Credentials file | On machines without a keychain, or when `UNIFI_CREDENTIAL_STORE=file` is set. `~/.config/unifi-cli/credentials.yaml`. | File mode `0600`. unifi-cli refuses to read it when group or others have access. The key is in plain text. |
| `UNIFI_API_KEY` | When you set it. | None beyond your process environment. It overrides both stores above. |

Because the configuration file holds no secrets, you can commit it to a dotfiles repository.

When you sign in, prefer `--api-key-stdin` or the interactive prompt over `--api-key`.
Command-line arguments are visible in the process list and end up in shell history.

`unifi logout` and `unifi ctx delete` remove the stored key.
They can't revoke it; do that where you created it.

The experimental `--sso` sign-in asks for your UI account password and one-time code, uses them once to create a Site Manager API key, and stores only that key.

## What goes where

unifi-cli makes network connections to these places and no others:

| Destination | When | What is sent |
| --- | --- | --- |
| Your controller, at the context's `address` | local contexts | API requests with the key in the `X-API-KEY` header |
| `api.ui.com` | cloud contexts | The same requests, forwarded to your console by the cloud connector, plus console listing and ISP metrics |
| The UI account sign-in service | `unifi login --sso` only | e-mail, password, one-time code |
| Your OTLP endpoint | only when `telemetry.otlpEndpoint` is set | traces of API calls |

There's no update check, no usage analytics and no crash reporting.
With tracing off, which is the default, a local context talks to your console and to nothing else.

With a cloud context, your requests and the controller's answers pass through Ubiquiti's cloud.
That's the same path the UniFi mobile app and unifi.ui.com use; if you'd rather keep management traffic on your own network, use a local context.

## TLS

Connections to `api.ui.com` are verified against your system's certificate authorities, with no way to turn that off.

Consoles ship with a self-signed certificate, so local contexts need a decision:

- `caFile` trusts one certificate you exported and checked. A man in the middle can't present it.
- `insecureSkipTlsVerify: true` trusts anything. The connection is still encrypted, but to whoever answers, and that party receives your API key in the first request.

On a home network you control end to end, skipping verification is a common and defensible shortcut.
On a network you share, or across a VPN you don't run, use `caFile`.
`unifi ctx describe` prints which of the two a context uses.

## Secrets in output

Objects on the controller contain secrets: WiFi passphrases, RADIUS shared secrets, VPN private and pre-shared keys, the device SSH password.

unifi-cli redacts them wherever it prints an object.
`describe`, `get --output yaml|json`, `export`, `diff` and `set --dry-run` show `<redacted>`; tables don't show secret fields at all.
A changed secret appears in a diff as `<redacted> → <redacted> (changed)`.

A field counts as secret when its name starts with `x_` (the controller's own convention), or mentions a passphrase, password, secret, private key, pre-shared key or token.
The rule is by name, so it's a net with a known mesh: a secret that a future Network version stores under an innocent field name would get through.
Look at an export before you publish it.

`--show-secrets` on `get` and `export` prints the real values.
The values then exist in your terminal's scrollback, in any file you redirect to, and in the context of any AI agent that ran the command.

`unifi export` writes its files readable by you alone.
A redacted export is safe to commit; an export made with `--show-secrets` is as sensitive as the keys in it.

## The log

The log file (`~/.local/state/unifi-cli/unifi.log`) records request paths, status codes, durations and errors.
It's created with mode `0600`.

Every record passes a filter that blanks attributes whose name looks like a key, password, secret, token, cookie or authorization header.
Request bodies aren't logged; a failed request logs the controller's short error message.

What the log does contain is the shape of your network: controller addresses, site names, device and client names in error messages.
Treat it as internal, and read an excerpt before attaching it to a public issue.

## Tracing

Tracing is off unless you set `telemetry.otlpEndpoint`, and it sends data only to that endpoint.
Spans carry the operation, the site, and the device or client an operation targets, by name, ID and MAC address.
They carry no API keys and no request bodies.

Point it at a collector you run.
A hosted tracing service would receive the names and MAC addresses of your devices.

## Limiting what a key can do

The controller, not unifi-cli, decides what a key may do.
Use that.

**Local keys inherit the role of the administrator who created them.**
A key created by a view-only administrator can read everything and change nothing.
That's the right key for dashboards, monitoring, drift detection in CI, and AI agents that should diagnose but not act.

**Give automation its own administrator.**
The audit log attributes changes to the key's owner, so a dedicated administrator for your CI job or your agent turns `unifi events get --audit` into an answer to "who did that".

**Site Manager keys reach every console of the account.**
A cloud key is broader than a local one by nature.
For automation that manages one site, a local key on that console is the smaller grant.

**Rotate after exposure.**
If a key was in a shell history, a CI log or a world-readable file, delete it on the console or at unifi.ui.com and sign in with a new one: `unifi login --name <context>` replaces the stored key.

## Guard rails against yourself

Not every incident is an attacker.

- Commands that take something offline or delete something ask for confirmation, and refuse to run unattended without `--yes`.
- Disabling a device's own uplink port needs `--force` on top of that.
- `apply` never deletes unless you pass `--prune`, and prune is limited to the kinds your manifests contain.
- Every configuration change has a preview: `--dry-run` or `unifi diff`.
- `--context` and `--site` on the command line make the target explicit, and the [prompt segment](../guides/prompt.md) keeps the current one in view.

These reduce accidents.
They aren't access control; a key that may change the network can change it.

## The demo controller

`unifi-mock` ships with fixed, public credentials by design.
Never expose it to a network you don't trust, and never point real devices at it.

## Report a vulnerability

Please don't open a public issue for a security problem.
The repository's [security policy](https://github.com/SpechtLabs/unifi-cli/blob/main/SECURITY.md) explains how to report one privately, and how to verify a release's cosign signature.
