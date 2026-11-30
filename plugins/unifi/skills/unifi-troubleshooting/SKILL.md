---
name: unifi-troubleshooting
description: Use when the `unifi` CLI (unifi-cli) fails to connect or authenticate (TLS certificate errors, 401, 403, timeouts, rate limits, missing endpoints on older controllers), or when diagnosing a problem on a UniFi network with it - a device or access point that is offline, slow or dropping WiFi, weak signal, a client that cannot connect, PoE not delivering power, a port that negotiated a low speed, or finding out what changed before an outage.
---

# unifi: troubleshooting

Two kinds of problems: the CLI cannot do its job, or the network has a problem and the CLI is the tool to find it.
Load the `unifi` skill for the grammar and the safety rules; they apply here in full. Diagnosis is read-only. Propose fixes; do not execute them unasked.

## Part 1: the CLI fails

### First command, always

```bash
unifi ctx describe -o json     # resolves the context and asks the controller for version and sites
unifi ctx describe             # same as text, with the failure and its advice if unreachable
```

It tells you the account type (`local` or `cloud`), the address or console ID, how TLS is handled (pinned or own certificate, or not verified), which credential store answers, and whether the controller is reachable.
It is also a health check: it exits 1 when the controller cannot be reached or rejects the key.
If this works and another command fails, the problem is specific to that command (permission or a missing endpoint), not the connection.

### Read the error properly

Errors go to stderr. The first line is the most specific failure, the second line what the command was trying to do, then an `Advice:` list. A `Caused by:` section appears only when there is an underlying cause worth reading (`connection refused`, a certificate error), and it carries the controller's own explanation as `the controller says: ...` when the controller gave one. HTTP status codes and paths are not printed; they are in the log. Quote the first two lines when you report to the user.

### The log

```bash
LOG=$(unifi config path -o json | jq -r .logFile)
UNIFI_LOG_LEVEL=debug unifi <the failing command> >/dev/null 2>&1
tail -n 30 "$LOG" | jq -r '[.level, .msg, .method, .path, .status, .error] | map(. // "") | @tsv'
```

At debug level every request is logged with method, path, status and duration.
A failed request leaves exactly one `request failed` line (level WARN) with `method`, `path`, `status`, `attempts` and the controller's `message`; fallbacks the CLI expects, such as probing an endpoint an older controller lacks, are logged at debug level only.
Paths starting with `/integration/v1/` are the official API; `/api/s/` and `/v2/api/` are the controller's internal API.
The log contains no API keys.

### Error catalog

| Error | Cause | Resolution |
| --- | --- | --- |
| `No context is selected.` | never signed in, or the context was deleted | user runs `unifi login` |
| `Context "x" does not exist.` | wrong `--context` | `unifi ctx get -o json` |
| `The TLS certificate of "..." is not trusted.` | console's self-signed certificate | user signs in again with `--pin-certificate` (trusts exactly the presented certificate; they should compare the printed SHA-256 fingerprint with the console's), reusing `--name` to replace the context. `--ca-file <pem>` and `--insecure-skip-tls-verify` are the alternatives |
| `The certificate of the controller at "..." is not trusted: it no longer matches the certificate pinned for it.` | the console presents a different certificate than the pinned one | stop and show the user both SHA-256 fingerprints from the advice (pinned and presented). Expected after a factory reset or renewal; otherwise possible interception. Only the user re-pins, with the `unifi login --local --address ... --pin-certificate` command the message prints, after comparing the presented fingerprint with the console's |
| `The certificate cannot be pinned: it is not valid for the address` | certificate issued to another name (`unifi.local` vs an IP) | sign in with the name the certificate was issued to as `--address` |
| `The controller rejected the API key.` | key deleted, expired, or of the wrong type | user creates a new key and runs `unifi login`. Check `echo ${UNIFI_API_KEY:+set}`: when set, it overrides every stored key. For a key made by `login --sso`, `unifi ctx describe` shows its name and expiry |
| `The API key could not be verified with the UniFi Site Manager.` | a console key used for cloud sign-in, or a truncated key | cloud needs a key from unifi.ui.com; console keys need `unifi login --local` |
| `The API key is not allowed to do this.` | key of a view-only administrator | reads work; changes need a key with write access. Report, do not work around |
| `The controller at "..." cannot be reached` / `did not answer in time` / `refused the connection` | wrong address or port, off-network, VPN down, console offline | check the address in `unifi ctx describe`; UniFi OS consoles use 443, self-hosted servers 8443. For cloud contexts: `unifi consoles get -o json` shows whether the console is online |
| `The controller's hostname in "..." cannot be resolved.` | DNS; `unifi.local` needs mDNS | use the IP address |
| `The controller is rate limiting requests.` | too many requests on this key | wait a minute, then make fewer, broader calls. Reads are already retried 3 times |
| a new site, client or name is missing from output | cached answer (sites and version 10 min, completion 60 s) | repeat with `--no-cache` |
| `has the field "x", which no object of its kind on this site has` | typo in `--set` or a manifest | use the suggested field name |
| `is defined by the system and cannot be changed or deleted` | built-in object | not changeable; report it |
| `The script leaves the ... without applying its N staged change` | `unifi shell` script without `commit` | add a `commit` line (or `abort`) before leaving the mode |
| `The controller does not know "/..."` | endpoint missing on this UniFi Network version | official API needs Network 9.0+; newer kinds need newer versions. For `export`: `--skip-unavailable` |
| `The controller failed to handle the request` | Network application restarting or updating | retry after a minute |
| `This action needs confirmation, and no terminal is attached to ask.` | destructive command without `--yes` | ask the user; see the `unifi` skill |
| `uses a local account, which knows only its own controller and no consoles` | `unifi consoles` on a local context | consoles exist for cloud contexts only |
| `leaves "..." redacted, and the controller has no value to keep for it` | applying a redacted secret to a new object | see the `unifi-config-as-code` skill |

The keychain can also be the problem: `unifi login` falls back to a credentials file when the OS keychain is missing or does not answer within 3 seconds, and `UNIFI_CREDENTIAL_STORE=file` skips the keychain entirely (it must then be set for every later command too).

Things only the user can fix: signing in, creating or rotating keys, trusting a certificate, joining the VPN. Say exactly which command they need to run.

### Version facts

```bash
unifi version -o json
unifi ctx describe -o json | jq .        # includes the UniFi Network version
```

Commands backed by the internal API (ports, events, statistics, `settings`, and kinds with `"api": "internal"` in `unifi resources get -o json`) can break after a UniFi Network update. If a field is missing or renamed, `unifi <subject> describe <name> -o json` shows what the controller has now.

## Part 2: the network has a problem

Work from broad to narrow, read-only, and prefer few calls with local `jq` filtering.

### Triage: three commands

```bash
unifi devices get -o json > /tmp/unifi-devices.json
unifi clients get -o json > /tmp/unifi-clients.json
unifi events get --since 24h --severity warning -o json > /tmp/unifi-events.json
```

```bash
jq -r '.[] | select(.state != "ONLINE") | [.name, .type, .state, .uplink.deviceName // "-"] | @tsv' /tmp/unifi-devices.json
jq -r '.[] | [.time, .severity, .category, .subject, .message] | @tsv' /tmp/unifi-events.json | head -40
```

For site-level health (WAN status, latency, packet loss, failover), take one snapshot: `unifi dashboard -o json | jq .stats`.

### A device is offline

```bash
unifi devices describe "<device>" -o json | jq '{state, ip, version, uplink}'
unifi events get --filter 'subject == "<device>"' --since 7d -o json | jq -r '.[] | [.time, .message] | @tsv'
```

Then follow the uplink upward: `uplink.deviceName` and `uplink.portIdx` name the switch port it hangs off.

```bash
unifi ports get "<uplink device>" <portIdx> -o json | jq '{name, up, enabled, speedMbps, poeMode, poeActive, poeWatts}'
```

Read the port: `enabled: false` means someone disabled it; `up: false` with `poeActive: false` on a PoE-powered device means no power or no cable; `poeMode: "off"` means PoE was turned off (check `unifi events get --audit`).
If the upstream device is offline too, that is the real problem: repeat one level up. `unifi topology -o json` gives the whole tree at once.

Possible fixes to propose (not run): `unifi ports poe <dev> <port> auto`, `unifi ports enable <dev> <port>`, `unifi ports cycle <dev> <port>`.

### WiFi is slow or drops

```bash
# Clients with weak signal or bad experience, worst first
jq -r '.[] | select(.type == "WIRELESS") | select(.signalDbm < -70 or .experience < 80)
       | [.name, .signalDbm, .experience, .band, .channel, .uplinkDeviceName] | @tsv' /tmp/unifi-clients.json | sort -t$'\t' -k2n

# Clients per access point and band
jq -r '.[] | select(.type == "WIRELESS") | [.uplinkDeviceName, .band] | @tsv' /tmp/unifi-clients.json | sort | uniq -c

# Radios: channel, utilization, interference
jq -r '.[] | select(.type == "ap") | .name as $n | .radios[]? | [$n, .band, .channel, .channelWidthMHz, .clients, .utilizationPercent, .interferencePercent] | @tsv' /tmp/unifi-devices.json
```

How to read it:

- Weak signal (`signalDbm` below about -70) on one client: distance or obstruction; on many clients of one AP: placement or transmit power.
- High `utilizationPercent` or `interferencePercent` on a radio: a crowded channel. Two APs on the same 2.4 GHz channel next to each other is a common cause.
- Many clients on 2.4 GHz that support 5 GHz: band steering may be off (`unifi wifi describe <ssid> -o json`, field `bandSteeringEnabled`).
- An AP with `uplink.wireless: true` is meshed; its clients share airtime with the backhaul and are slower by design.
- Roaming or disconnect storms show in `unifi events get --category client --since 2h -o json`.

### One client cannot connect or has no network

```bash
unifi clients get --filter 'name contains "<fragment>" || hostname contains "<fragment>" || mac contains "<fragment>" || ip contains "<fragment>"' -o json
unifi clients get --blocked -o json | jq -r '.[].name'
unifi known-clients get '<mac>' -o json                     # record with alias, fixed IP, blocked flag
unifi events get --filter 'subject == "<client name>" || message contains "<client name>"' --since 24h -o json | jq -r '.[] | [.time, .message] | @tsv'
```

Check, in order: is it blocked; which network and VLAN did it land on (`network`, `vlan`); does a fixed IP conflict; is the SSID enabled (`unifi wifi get -o json`); does a firewall policy between its zone and the destination block it (`unifi firewall zones get -o json`, `unifi firewall policies get -o json`).
A client that is not in the list at all is not associated: the problem is before the network (wrong passphrase, out of range, SSID disabled).

### PoE problems

```bash
unifi ports get "<switch>" --poe -o json | jq -r '.[] | [.idx, .name, .poeMode, .poeWatts, .connectedTo] | @tsv'
unifi ports get "<switch>" -o json | jq -r '.[] | select(.poeCapable and (.poeActive | not)) | [.idx, .name, .poeMode, .up] | @tsv'
unifi devices describe "<switch>" -o json
unifi events get --category device --since 7d --filter 'message contains "poe"' -o json
```

A PoE-capable port with `poeMode: "auto"`, a device plugged in and `poeActive: false` points at the cable, the device, or an exhausted PoE budget (look for overload events).

### A link is slower than it should be

```bash
unifi ports get --filter 'up' -o json \
  | jq -r '.[] | .device as $d | .ports[] | select(.speedMbps < .maxSpeedMbps) | [$d, .idx, .name, .speedMbps, .maxSpeedMbps, .connectedTo] | @tsv'
```

A gigabit-capable device that negotiated 100 Mbit/s usually has a damaged cable pair or a bad connector. `fullDuplex: false` is a negotiation problem. Many IoT devices and cameras are 100 Mbit/s by design; check before calling it a fault.

### What changed before it broke?

```bash
unifi events get --audit --since 24h -o json | jq -r '.[] | [.time, .actor, .message] | @tsv'
unifi events get --category update --since 7d -o json | jq -r '.[] | [.time, .subject, .message] | @tsv'
unifi devices get -o json | jq -r '.[] | select(.state == "ONLINE") | [.name, (.uptimeSeconds / 3600 | floor)] | @tsv'   # uptime in hours; a small number means a recent restart
```

If the site's configuration is kept as manifests, `unifi diff -f <dir> --recursive` shows every difference between the repository and the controller (see the `unifi-config-as-code` skill).

## Reporting

Give the user: what you checked, what you found with the evidence (names, values, timestamps), the most likely cause, and the exact command that would fix it, with what it interrupts.
Do not run the fix until they say so.
