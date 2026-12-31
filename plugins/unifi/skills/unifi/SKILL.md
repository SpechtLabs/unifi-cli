---
name: unifi
description: Use when inspecting or changing a UniFi network with the `unifi` CLI (unifi-cli) - listing clients or devices, finding what is offline or has weak WiFi signal, blocking a client, restarting a device, turning PoE off or power-cycling a switch port, renaming ports, reading or changing networks, WiFi, firewall, DNS or VPN settings, or reading the controller's event and audit log. Also use when the user mentions UniFi, Ubiquiti, a UDM, UCG or USW device, or an SSID or VLAN on their home or office network and the `unifi` binary is available.
---

# unifi: operate a UniFi network from the command line

`unifi` is the binary of unifi-cli, a client for the UniFi Network application.
Use it instead of calling the controller's HTTP API by hand: it handles authentication, site selection, the split between the official and the internal API, and it prints JSON.

It covers UniFi Network only. Protect (cameras) and Access (doors) are not supported.

## Rules

1. **Pass `--output json` on everything you parse.** The default output is a table for people; its columns are truncated and its layout changes with the terminal.
2. **Never guess names.** List contexts, sites, devices, clients and ports first, and use names exactly as returned.
3. **Read before you change.** Look at the current state, then preview: `--dry-run` on `set`, `unifi diff` before `unifi apply`.
4. **`--yes` means a person approved it.** Every verb that changes something accepts `--yes`, but only passes it meaningfully where the CLI would ask: when something live goes offline or is destroyed. Show the user what will happen (the command, the target, the dry-run or diff output) and wait for their go-ahead before running anything with `--yes`. Never add `--yes` or `--force` on your own initiative.
5. **Be explicit about the target on changes.** Pass `--context` and `--site` on every command that changes something.
6. **Never pass `--show-secrets`** unless the user asks for a secret by name. Passphrases and keys would end up in your context.
7. **Never restart, power-cycle, disable, block, forget or delete** anything the user did not ask for, even to "fix" a problem you found. Report it and propose the command instead.

## Grammar

```text
unifi [--context <ctx>] [--site <site>] <subject> <verb> [name...] [flags] --output json
```

- The subject comes first: `unifi clients get`, never `unifi get clients`.
- `get` lists, or shows one object when given a name. `list` and `ls` are aliases.
- `describe` shows one object in full.
- Configuration subjects add `create`, `set`, `edit`, `enable`, `disable`, `delete`.
- `unifi <subject> --help` lists the verbs; `unifi <subject> <verb> --help` lists flags, filter fields and examples. Read it when unsure; it is short and accurate.
- `-f` is not one flag: it is `--filename` on `apply`, `diff` and `create`, and `--follow` on `events get`. `--filter` has no short form. Spell `--filter` out, always.

Global flags, valid on every command:

| Flag | Meaning |
| --- | --- |
| `--context <name>` | Controller and account to use instead of the current context |
| `--site <name>`, `-s` | Site to act on instead of the context's default |
| `--output json\|yaml\|text\|wide`, `-o` | Output format |
| `--no-cache` | Ask the controller for everything. The CLI caches a controller's site list and version for 10 minutes; pass this (or set `UNIFI_NO_CACHE=1`) when something was just changed outside the CLI, such as a site created in the web interface |

## Start of every session

```bash
unifi ctx get --output json        # contexts; "current": true marks the active one
unifi sites get --output json      # sites of that controller; "current": true marks the default
```

If `unifi ctx get` returns an empty list or a command fails with "No context is selected", the user has not signed in.
`unifi login` is interactive: ask the user to run it themselves. Do not try to sign in for them.

If there are several contexts or sites and the user did not say which, ask.

## Reading (always safe)

| Question | Command |
| --- | --- |
| Who is on the network? | `unifi clients get -o json` |
| One client in full | `unifi clients describe <client> -o json` |
| What hardware is there, and is it up? | `unifi devices get -o json` |
| What is offline / needs a firmware update / waits for adoption? | `unifi devices get --offline -o json`, `--upgradable`, `--pending` |
| One device with its ports or radios | `unifi devices describe <device> -o json` |
| Ports of a switch | `unifi ports get <device> -o json` |
| One port | `unifi ports get <device> <port> -o json` |
| How is the site wired? | `unifi topology -o json` |
| Site health, WAN, traffic | `unifi dashboard -o json` (one snapshot; never run `unifi dashboard` without `-o json` or `--once`) |
| What happened? | `unifi events get --since 2h -o json` |
| Who changed what? | `unifi events get --audit --since 24h -o json` |
| Networks, WiFi, firewall, DNS... | `unifi networks get -o json`, `unifi wifi get -o json`, `unifi firewall policies get -o json`, `unifi dns get -o json` |
| Which configuration kinds exist? | `unifi resources get -o json` |
| Controller administrators | `unifi users get -o json` |

A list prints a JSON array (possibly empty, exit code 0). A single object by name prints one object.

Clients, devices and ports answer to their name, MAC address, IP address or ID. A partial name works only when it matches exactly one object; otherwise the error lists the candidates.

### Field notes

- Client `type` is `WIRED`, `WIRELESS` or `VPN`. Device `type` is `gateway`, `switch` or `ap`; `state` is `ONLINE`, `OFFLINE` or `PENDING_ADOPTION`.
- `txRateBps`/`txBytes` on a client are what the network sends **to** the client (download, the table's DOWN column). `rxRateBps`/`rxBytes` are the client's upload.
- Rates are bits per second, sizes are bytes, `signalDbm` is negative (closer to 0 is stronger; below -70 is weak), `experience` is 0 to 100.
- A device's uptime is `uptimeSeconds`. In filters, `uptime<1d` also works.
- Enumerated values in JSON keep the controller's spelling (`GATEWAY`, `WPA2_PERSONAL`); tables show friendlier labels. Use the JSON spelling in flags, filters and manifests.
- Times are RFC 3339 in UTC.

## Finding things: shortcuts and filters

Shortcut flags cover the common cases: `--wired`, `--wireless`, `--guests`, `--blocked`, `--network <name>` on clients; `--offline`, `--upgradable`, `--pending`, `--type gateway|switch|ap` on devices; `--up`, `--down`, `--poe` on ports; `--since`, `--severity info|warning|critical`, `--category device|client|security|admin|update|system` on events.

`--filter` takes a filt-rs expression, documented in the [filter reference](https://unifi-cli.specht-labs.de/reference/filters):

```text
field == "text"   field != "text"   field contains "sub"   field startswith "pre"   field endswith "suf"
field like "glob*"   field matches "regex"   field in ["a", "b"]   field < n   field >= n
a && b   a || b   !a   (a || b) && c   field (true when set)
```

- Fields are the JSON field names. A wrong field fails and lists the valid ones. There is no free-text search; name the field.
- Text values always go in double quotes: `--filter 'uplinkDeviceName == "Core Switch"'`. A bare word is a field name.
- No unary minus: write `signalDbm < 0 - 70`.
- Durations are native (`uptime < 7d`); timestamps compare with `ago(1h)`, `now()` and `datetime("2026-03-14T08:00:00Z")`.
- Sizes, rates and IPs go through helpers: `rxBytes > size("10GB")`, `txRateBps > rate("20Mbps")`, `ip(ip) >= ip("192.168.1.10")`.
- Always single-quote the whole expression for the shell.

`--sort <key>`, `--reverse` and `--limit <n>` apply after filtering.

Prefer one unfiltered `get -o json` plus local `jq` over many filtered calls: each call costs API requests, and controllers rate-limit.

## Changing things

### The confirmation rule

There is one rule: the CLI asks only when something live goes offline or something is destroyed. Without a terminal it fails instead of asking:

```text
✗ This action needs confirmation, and no terminal is attached to ask.
```

That is your cue to stop and ask the user, not to retry with `--yes`.

| Asks | When |
| --- | --- |
| every `delete`, `clients forget`, `devices forget` | always |
| `clients block` | the client is connected |
| `devices restart`, `devices upgrade` | the device is online |
| `ports disable`, `ports set --disable` | the port has link or delivers power |
| `ports poe <dev> <port> off`, `ports cycle` | the port powers something |
| `<subject> disable` | the object is in use (an SSID, a firewall policy) |
| `unifi apply --prune` | it would delete something |

Everything else runs immediately: `create`, `set`, `enable`, `ports set`, `ports enable`, `ports rename`, `ports poe ... on|auto`, `clients unblock`, `clients reconnect`, `devices locate`, and `unifi apply` without `--prune`.
For these, the preview is your responsibility:

```bash
unifi networks set IoT --vlan 21 --dry-run -o json
unifi settings updates set --hour 4 --dry-run
```

Port and device actions have no dry run. Read the current state first (`unifi ports get <device> <port> -o json`) and tell the user what will change.

### What a change returns

Every command that changes something prints the same JSON shape with `-o json`:

```json
{
  "status": "ok",
  "action": "poe",
  "target": {"kind": "port", "name": "Core Switch", "id": "608f48ee-...", "mac": "02:15:6d:00:01:02", "ports": [10]},
  "changes": ["Turned PoE off on port 10 \"Camera Driveway\" of Core Switch."],
  "message": "Turned PoE off on port 10 \"Camera Driveway\" of Core Switch."
}
```

- `status` is `ok` (changed), `unchanged` (already in the wanted state; exit code 0) or `failed`.
- `dryRun: true` marks the result of `--dry-run`; its `changes` say what would change.
- Verbs that accept several targets (`clients block|unblock|reconnect`, `devices restart|upgrade|locate`) always print an **array**, one result per target, also for one target. A target that fails does not stop the others: it appears as `"status": "failed"` with the reason in `message`, and the exit code is 1. On exit 1 from such a verb, still parse stdout and report per target. Other verbs print one object.
- Actions are state-aware: blocking a blocked client or disabling a disabled port is `unchanged`, not an error. Check `status` instead of assuming a change happened.

### Ports by name

Device first, port second. A port is its name or its number; lists and ranges work where several ports make sense: `5,6,7`, `9-12`, `1-4,NAS`.

```bash
unifi ports get "Core Switch" -o json                           # fields: idx, name, up, enabled, poeActive, poeWatts, poeMode, profile, connectedTo, uplink
unifi ports get "Core Switch" 9-12 -o json                      # some ports
unifi ports get --poe -o json                                   # PoE draw of every switch on the site
unifi ports poe "Core Switch" "Camera Driveway" off --yes       # PoE off (asks when the port powers something)
unifi ports poe "Core Switch" "Camera Driveway" auto            # PoE back on
unifi ports cycle "Core Switch" "Camera Driveway" --yes         # power-cycle what the port powers
unifi ports set "Core Switch" 8 --name "Camera Porch" --profile IoT --poe auto
unifi ports set "Office Switch" 7 --network Trusted             # native network
unifi ports disable "Core Switch" Spare
unifi ports enable "Core Switch" Spare
```

Before touching a port, check two fields:

- `uplink: true` means the port connects the switch itself to the network. Disabling it cuts the switch off for good; the CLI refuses without `--force`. Do not use `--force`.
- `connectedTo` names what hangs off the port. If it is another switch or an access point, everything behind it goes down too. Say so to the user.

### Clients and devices

```bash
unifi clients block <client>... --yes       unifi clients unblock <client>...
unifi clients reconnect <client>...         # disconnects so the client connects again
unifi devices locate <device>...            unifi devices locate <device>... --off
unifi devices restart <device>... --yes     # everything behind it drops for 1-3 minutes; refused for an offline device
unifi devices upgrade <device>... --yes     # restarts the device; several are done from the edge of the network inwards
unifi devices adopt <device>
```

Before restarting a device, run `unifi topology -o json` and tell the user what is downstream of it.

### Configuration objects

Subjects: `networks`, `wifi`, `firewall zones|policies|groups`, `acls`, `dns`, `ddns`, `traffic rules|routes|qos|lists`, `content-filters`, `port-profiles`, `port-forwards`, `routes`, `internet`, `vpn servers|clients|site-to-site`, `radius`, `known-clients`, `vouchers`, `settings`.

```bash
unifi networks get IoT -o yaml                      # the complete object; its field paths are what --set takes
unifi networks set IoT --vlan 21 --dry-run          # typed flag
unifi networks set IoT --set ipv4Configuration.dhcpConfiguration.leaseTimeSeconds=86400 --dry-run
unifi networks create Lab --vlan 50 --subnet 192.168.50.1/24    # --subnet is the gateway address with the prefix length
unifi wifi set "Guest WiFi" --enabled=false         # switches take the =false form to turn something off
unifi dns create nvr.home.arpa --type A_RECORD --value 192.168.40.50
unifi firewall policies create "Block Guests to Servers" --action BLOCK --source Hotspot --destination Servers
```

- `--set path=value` sets any field; the value is parsed as YAML (`20` number, `true` boolean, `[a,b]` list). `--unset path` removes or clears a field.
- **Unknown fields are rejected.** A field that no object of the kind on the site has fails with a "Did you mean" suggestion, for `--set` and for manifests. Fix the name. Do not reach for `--force`, and never invent field names: read an existing object with `-o yaml` first.
- **Devices** are configured with `unifi devices set|edit` (IP settings, ports, radios, LEDs); read the field paths with `unifi export devices`, not `devices get -o yaml`. Ports are keyed by number: `--set port_overrides.12.name=NAS`. Wrong IP settings can cut a device off, so always `--dry-run` first.
- Flag values are validated (VLAN 1 to 4094, enum values); the error lists what is valid.
- **Same-named objects**: the command fails and lists candidates. Pass `--id <id>`; on `get` and `describe` the key-field flags also pick (`--source`/`--destination` for firewall policies, `--type` for DNS records).
- **Secrets never go on the command line.** `unifi wifi create` needs `--passphrase-stdin` with the passphrase piped in (8 to 63 characters) for the personal security modes. `--set` refuses any path that names a secret (also nested, such as `securityConfiguration.passphrase`); `set` and `create` take those with `--set-stdin <path>` and the value piped in. A secret inside a list item (one RADIUS server's `x_secret`) is refused by both flags: it needs `edit` by the user or a manifest with `unifi apply`. Do not ask the user to paste a passphrase into the chat; have them pipe it from a file or a password manager.
- Objects marked "system defined" (built-in firewall policies and zones) and the default network cannot be changed or deleted. Report that; do not look for a workaround.
- `edit` opens an editor and will hang you. Use `set`, or the manifest workflow.
- `unifi settings` has keys instead of names (`unifi settings get -o json`, `unifi settings get <key>`), no create or delete, and typed shortcuts: `settings updates`, `settings cybersecure`, `settings ha`, `settings management`, each with `get` and `set --dry-run`.
- Kinds whose `api` is `internal` in `unifi resources get -o json` use undocumented controller fields (snake_case) that can change between UniFi Network versions.

For more than two or three related changes, or anything the user wants reviewed or versioned, use the manifest workflow (`unifi export`, `unifi diff`, `unifi apply`) from the `unifi-config-as-code` skill.

## Commands that will hang you

| Do not run | Run instead |
| --- | --- |
| `unifi dashboard` | `unifi dashboard -o json` or `unifi dashboard --once` |
| `unifi topology --watch` | `unifi topology -o json` |
| `unifi shell` | the plain commands. If you must: `unifi shell -c "<command>"`; staged modes (`network`, `wifi`, `resource`) apply only on an explicit `commit` line, a script that leaves one without it fails, `--output json` is rejected (end a `show` with `\| json`), `>` redirection is refused (redirect the whole `unifi shell -c ...` instead), and a line that would ask (blocking a connected client, `poe off` on a port that powers something) fails unless the script runs with `--yes`, which needs the user's approval like everywhere else |
| `unifi login`, `unifi ctx use`, `unifi sites use`, `unifi theme use` (no argument) | ask the user, or pass the name |
| `unifi <subject> edit`, `unifi config edit` | `set --set ...`, `unifi config set` |
| `unifi events get --follow` (also spelled `-f`) | `unifi events get --since <duration>` |

## Exit codes and errors

| Code | Meaning |
| --- | --- |
| 0 | Success. An empty list is a success. |
| 1 | Failure. The message, advice and causes are on stderr as text. For multi-target verbs: at least one target failed; stdout still has every result. |
| 2 | `unifi diff` only: differences found. Not an error. |
| 130 | Interrupted, also at a confirmation prompt. |

Errors are written for people and for you. The first line is the most specific failure, the second what the command was doing, then advice lines that usually name the fix. HTTP details are not shown; they are in the log.
A no-op is not an error: "already blocked", "nothing to change" exit 0 with `status: unchanged`.
On a failure nothing is printed to stdout, so never parse stdout after a non-zero exit (except `unifi diff` with code 2).

| Message starts with | Meaning | What to do |
| --- | --- | --- |
| `No client matches` / `matches 3 clients` | wrong or ambiguous name | list, then use the exact name, MAC or ID |
| `3 firewall policies ... are named` | several objects share the name | pass `--id <id>` from the candidates in the message |
| `has the field "x", which no object of its kind on this site has` | unknown field in `--set` or a manifest | use the suggested field; read a real object with `-o yaml` |
| `is defined by the system and cannot be changed or deleted` | built-in object | report it; create a separate object if the user wants different behaviour |
| `needs a WiFi passphrase` | `wifi create` without a passphrase | have the user pipe it in with `--passphrase-stdin` |
| `is offline, so it cannot be restarted` | device unreachable | follow its uplink; see the `unifi-troubleshooting` skill |
| `The filter refers to the unknown field` | filter typo | use a field from the list in the message |
| `This action needs confirmation` | destructive action without `--yes` | ask the user |
| `The API key is not allowed to do this` (403) | read-only key | tell the user; do not look for a workaround |
| `The controller rejected the API key` (401) | key invalid or expired | the user must run `unifi login` |
| `The TLS certificate ... is not trusted` | self-signed console certificate | the user must sign in again (`unifi login --local ... --pin-certificate`); see the `unifi-troubleshooting` skill |
| `... no longer matches the certificate pinned for it` | the console's certificate changed | stop, show the user both fingerprints from the message; never re-pin on your own |
| `cannot be reached` / `did not answer in time` / `refused the connection` | network path | run `unifi ctx describe`; report its output |
| `The controller is rate limiting requests` | too many calls | wait a minute; make fewer, broader calls |
| output looks stale (a new site or name is missing) | cached site list | run once with `--no-cache` |
| `The controller does not know "/..."` (404) | endpoint missing on this Network version | report it; the feature needs a newer UniFi Network |
| `is the uplink of` | you tried to disable an uplink port | stop; do not pass `--force` |

For connection and permission problems, and for network diagnosis recipes, load the `unifi-troubleshooting` skill.

## Recipes

**Which clients have weak WiFi signal?**

```bash
unifi clients get --wireless --filter 'signalDbm < 0 - 70' -o json \
  | jq -r 'sort_by(.signalDbm)[] | [.name, .signalDbm, .experience, .uplinkDeviceName, .band] | @tsv'
```

Report the access point too: several weak clients on one AP point at placement or channel, one weak client points at the client.

**Turn PoE off on a port**

```bash
unifi ports get "Core Switch" -o json | jq '.[] | select(.name | test("driveway"; "i"))'   # confirm the port, what it powers, that it is not an uplink
# show the user: device, port number and name, connectedTo, poeWatts; wait for approval
unifi --context home --site Default ports poe "Core Switch" "Camera Driveway" off --yes -o json | jq '{status, changes}'   # ok, or unchanged if it already was off
unifi ports get "Core Switch" "Camera Driveway" -o json | jq '{poeMode, poeActive}'           # verify
```

**Back up the site's configuration**

```bash
unifi export --dir "unifi-backup-$(date +%F)"      # one YAML file per object; secrets read <redacted>
```

Tell the user that secrets are redacted, so this restores everything except passphrases and keys.
Only use `--show-secrets` if they ask for a backup that includes secrets, and then say that the files hold them in plain text.

**What changed in the last hour?**

```bash
unifi events get --audit --since 1h -o json | jq -r '.[] | [.time, .actor, .message] | @tsv'   # what administrators did
unifi events get --since 1h --severity warning -o json                                          # what went wrong
```

**What is offline, and what does it take down?**

```bash
unifi devices get --offline -o json | jq -r '.[] | [.name, .type, .uplink.deviceName, .uplink.portIdx] | @tsv'
unifi topology -o json
```

**Who is using the bandwidth?**

```bash
unifi clients get --sort down --limit 10 -o json | jq -r '.[] | [.name, .txRateBps, .network] | @tsv'   # right now
unifi clients get --sort usage --limit 10 -o json | jq -r '.[] | [.name, (.txBytes + .rxBytes)] | @tsv' # in total
```

**Block a device the user does not recognize**

```bash
unifi clients describe <mac-or-name> -o json     # show vendor, network, uplink, connectedAt to the user first
unifi --context <ctx> --site <site> clients block <mac> --yes
```

## Command reference

| Subject | Verbs |
| --- | --- |
| `ctx` | `get`, `current`, `describe [--offline]` (exits 1 when unreachable), `use <name>`, `set`, `rename`, `delete` |
| `sites` | `get`, `use <site>` |
| `consoles` | `get`, `describe` (cloud contexts only) |
| `clients` | `get`, `describe`, `block <client>...`, `unblock <client>...`, `reconnect <client>...`, `forget` |
| `devices` | `get`, `describe`, `restart <device>...`, `locate <device>... [--off]`, `upgrade [device]... [--all]`, `adopt`, `forget` |
| `ports` | `get [device] [ports]`, `get --poe`, `set`, `rename`, `enable`, `disable`, `poe <on\|off\|auto\|cycle>`, `cycle` |
| `events` | `get [--audit] [--since] [--severity] [--category] [--filter]` |
| `users` | `get`, `describe` (read-only) |
| configuration subjects | `get`, `describe`, `create [-f file]`, `set [--dry-run] [--id]`, `enable`, `disable`, `delete` |
| `settings` | `get`, `describe <key>`, `set <key> [--dry-run]`; shortcuts `updates`, `cybersecure`, `ha`, `management` |
| `resources` | `get [--api official\|internal]` |
| (no subject) | `export`, `diff`, `apply`, `dashboard -o json`, `topology -o json`, `version` |
