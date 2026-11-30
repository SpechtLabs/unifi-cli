---
title: Troubleshooting
createTime: 2026/11/30 10:00:00
---

When a command fails, unifi-cli prints what went wrong, a list of things to try, and the chain of causes underneath.
This page explains the failures you're most likely to meet and how to get more detail when the message isn't enough.

## Start here

```bash
unifi ctx describe
```

This one command checks the three things most failures come down to: the address, the TLS certificate and the API key.
It shows what the current context resolves to, asks the controller for its version and sites, and reports `reachable` or the reason why not.

If `unifi ctx describe` works and another command doesn't, the problem is specific to that command, usually a permission or a missing endpoint.

## Read an error

```console
$ unifi clients block "Guest-iPhone" --yes
✗ The client "Guest-iPhone" could not be changed.

  Advice:
    • Check that your API key may change the network; read-only keys cannot.
    • Use an API key that belongs to an administrator with write access to the site.
    • Details are in the log: ~/.local/state/unifi-cli/unifi.log

  Caused by:
    → The action "block" on client "Guest-iPhone" failed.
    → The API key is not allowed to do this.
    → POST /api/s/default/cmd/stamgr returned HTTP 403: api.err.NoPermission
```

The first line is what failed, in terms of what you asked for.
"Caused by" reads from the outside in, and its last line is the closest to the wire, which is the line to search for or to quote in a bug report.
Errors go to standard error and the exit code is 1.

## Read the log

Every request, retry and failure is written to a log file:

```bash
unifi config path                 # shows where it is
tail -n 20 ~/.local/state/unifi-cli/unifi.log | jq .
```

At the default level the log has failures and retries.
To see every request with its path, status and duration, run the failing command once more with debug logging:

```bash
UNIFI_LOG_LEVEL=debug unifi clients get > /dev/null
tail -n 20 ~/.local/state/unifi-cli/unifi.log | jq -r '[.level, .msg, .method, .path, .status] | @tsv'
```

The request paths tell you which API family a command used: `/integration/v1/...` is the official API, `/api/s/...` and `/v2/api/...` are the internal one.
The log holds no API keys, but it does name your hosts and devices.

## Connection problems

### The TLS certificate is not trusted

```text
✗ The TLS certificate of "https://192.168.1.1/proxy/network" is not trusted.
```

A console ships with a self-signed certificate, which no machine trusts by default.
Either export the certificate and trust exactly that one, or turn verification off for this controller:

```bash
unifi login --local --address https://192.168.1.1 --ca-file udm.pem --name home
unifi login --local --address https://192.168.1.1 --insecure-skip-tls-verify --name home
```

Signing in again with the same `--name` replaces the context.
The [login guide](login.md#self-signed-certificates) shows how to export the certificate.

If you did set a `caFile` and still get this error, the certificate probably doesn't cover the name you connect to.
A certificate issued for `unifi.local` doesn't match `https://192.168.1.1`; use the name in the address.

### The controller cannot be reached, refused the connection, or did not answer in time

Check the address first: `unifi ctx get` shows the controller of each context, and `unifi ctx describe` its address.
UniFi OS consoles listen on port 443 and self-hosted Network Servers on 8443.

For a local context, you have to be on a network that can reach the console, which usually means at home or on the VPN.
For a cloud context, the console has to be online and connected to the UI cloud; `unifi consoles get` shows its status.

A timeout from a cloud context with a healthy console is often the cloud connector being slow.
Try again, and if it persists, try a local context to rule out the console itself.

### The controller's hostname cannot be resolved

DNS.
`unifi.local` relies on mDNS, which doesn't cross VPNs and routers.
Use the IP address, or a name your DNS server knows.

## Authentication and permissions

### The controller rejected the API key (HTTP 401)

The key is wrong, was deleted, or has expired.
Check it where you created it: on the console under Settings → Control Plane → Integrations, or at unifi.ui.com under Settings → API Keys.
Then sign in again with the same `--name` to store a new one.

Two mix-ups produce the same message.
A Site Manager key doesn't work with `--local`, and a console key doesn't work for the cloud sign-in.
And if `UNIFI_API_KEY` is set in your environment, it overrides the stored key of every context, including the ones it doesn't belong to; `unifi ctx describe` shows `stored in the env credential store` when that's happening.

### The API key is not allowed to do this (HTTP 403)

The key belongs to an administrator who may not make this change, most often a view-only one.
Reads work with any key; changes need an administrator with write access to the site.

### The API key could not be stored

`unifi login` puts the key in the OS keychain.
On Linux that needs a running Secret Service (GNOME Keyring or KWallet) and an unlocked keyring.
On a headless machine without one, unifi-cli falls back to `~/.config/unifi-cli/credentials.yaml`, readable by you alone.
If a half-working keychain gets in the way, `UNIFI_CREDENTIAL_STORE=file` skips it altogether.

It refuses to read that file when group or others can access it.
Fix the mode with `chmod 600`, and rotate the key, because someone else on the machine may have read it.

## Rate limits

```text
✗ The controller is rate limiting requests.
```

The controller, or the cloud connector in front of it, answered with HTTP 429.
unifi-cli already retried: read requests get up to three attempts with a growing pause, and honor the wait the server asks for.

When you see this, something is asking too often.
The usual suspects are a dashboard with a refresh interval of a second or two, a script that calls unifi-cli in a tight loop, or several of either at once on the same key.
Raise the dashboard's interval (`unifi config set dashboard.refresh 15s`), and in scripts fetch a list once with `--output json` and filter it locally.

## Older controllers and missing endpoints

```text
✗ The controller does not know "/integration/v1/sites/.../firewall/zones".
```

The official Network API needs UniFi Network 9.0 or newer, and it grew with each release: zone-based firewall, ACL rules and DNS policies arrived later than sites, devices and clients.
A controller that predates an endpoint answers 404 for it.

What to do depends on the command.

- `unifi export` fails on the first kind the controller can't list. Pass `--skip-unavailable` to export the rest.
- For a single subject, there's no workaround short of updating the Network application.
- `unifi resources get --output wide` shows the path behind every kind, which tells you what to look for in the release notes.

The reverse case exists too.
Kinds served by the internal API can change shape when Ubiquiti updates the Network application.
If a `settings` field you scripted against is gone after an update, `unifi settings describe <key>` shows what the controller has now.

A self-hosted Network Server serves the application at the root of port 8443, without the `/proxy/network` prefix of UniFi OS consoles.
Sign in with the full URL including a trailing slash, so unifi-cli uses it as it is: `--address https://controller.example.net:8443/`.

## Usage errors

### This action needs confirmation, and no terminal is attached to ask

A command that takes something offline or deletes something was run from a script or a pipe.
Pass `--yes` once you're sure.

### No client matches, or "sonos" matches 3 clients

Names are matched against what the controller knows right now.
List the objects (`unifi clients get`), and when a partial name is ambiguous, use the full name, the MAC address or the ID.

### The filter refers to the unknown field

Filter fields are the JSON field names, not the column headers: the SIGNAL column is `signalDbm`.
The error lists the valid fields, and `--output json` shows them on real data.

### The output looks broken

Garbled boxes or question marks mean your terminal font lacks the glyphs.
Switch to 7-bit symbols with `unifi config set glyphs ascii`.

Wrong colors, such as dark text on a dark background, mean the background detection guessed wrong.
Pin it with `unifi config set colorScheme dark` or `light`.

A table that's missing columns you expected from `--output wide` is a terminal that's too narrow: columns that don't fit are dropped from the right.
Widen the terminal, or use `--output json`.

## Report a bug

Open an issue on [GitHub](https://github.com/SpechtLabs/unifi-cli/issues/new/choose) with:

- the output of `unifi version`,
- the UniFi Network version from `unifi ctx describe`, and the console model,
- the command and its full error output,
- the matching lines of the log at debug level.

Read the log excerpt before you post it.
It contains no keys, but it does contain names and addresses from your network.
