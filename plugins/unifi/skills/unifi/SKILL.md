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
4. **`--yes` means a person approved it.** Show the user what will happen (the command, the target, the dry-run or diff output) and wait for their go-ahead before running anything with `--yes`. Never add `--yes` or `--force` on your own initiative.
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

Global flags, valid on every command:

| Flag | Meaning |
| --- | --- |
| `--context <name>` | Controller and account to use instead of the current context |
| `--site <name>`, `-s` | Site to act on instead of the context's default |
| `--output json\|yaml\|text\|wide`, `-o` | Output format |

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
- Times are RFC 3339 in UTC.

## Finding things: shortcuts and filters

Shortcut flags cover the common cases: `--wired`, `--wireless`, `--guests`, `--blocked`, `--network <name>` on clients; `--offline`, `--upgradable`, `--pending`, `--type gateway|switch|ap` on devices; `--up`, `--down`, `--poe` on ports; `--since`, `--severity info|warning|critical`, `--category device|client|security|admin|update|system` on events.

`--filter` takes comma-separated terms that must all match:

```text
field=value   field!=value   field~substring   field!~substring   field^=prefix
field<n   field<=n   field>n   field>=n        bare-word (matches any text field)
```

- Fields are the JSON field names. A wrong field fails and lists the valid ones.
- Values understand units: `10GB`, `20Mbps`, `95%`, `2h`, `7d`.
- Quote values with spaces: `--filter 'uplinkDeviceName="Core Switch"'`.
- Always single-quote the whole expression; `<` and `>` are shell redirections otherwise.
- There is no OR. Fetch once and filter with `jq` instead.

`--sort <key>`, `--reverse` and `--limit <n>` apply after filtering.

Prefer one unfiltered `get -o json` plus local `jq` over many filtered calls: each call costs API requests, and controllers rate-limit.

## Changing things

### What asks for confirmation

These fail without a terminal unless `--yes` is passed, because they take something offline or destroy something:

`clients block`, `clients forget`, `devices restart`, `devices forget`, `devices upgrade`, `ports disable`, `ports set --disable`, `ports cycle`, `ports poe <dev> <port> off|cycle` (when the port powers something), every `delete`, and `unifi apply --prune`.

The error reads "This action needs confirmation, and no terminal is attached to ask."
That is your cue to stop and ask the user, not to retry with `--yes`.

### What does not ask

`create`, `set`, `enable`, `disable` on configuration subjects, `ports set` (except `--disable`), `ports enable`, `ports rename`, `ports poe ... on|auto`, `clients unblock`, `clients reconnect`, `devices locate`, and `unifi apply` without `--prune` all run immediately.
For these, the preview is your responsibility:

```bash
unifi networks set IoT --vlan 21 --dry-run -o json     # prints [{"path": "vlanId", "old": 20, "new": 21}]
unifi settings updates set --hour 4 --dry-run
```

Port and device actions have no dry run. Read the current state first (`unifi ports get <device> <port> -o json`) and tell the user what will change.

### Ports by name

Device first, port second. A port is its name or its number; `set`-style verbs on several ports take `5,6,7`, `9-12` or `1-4,NAS`.

```bash
unifi ports get "Core Switch" -o json                           # find the port: fields idx, name, up, poeActive, poeWatts, profile, connectedTo, uplink
unifi ports poe "Core Switch" "Camera Driveway" off --yes       # PoE off (needs --yes when the port powers something)
unifi ports poe "Core Switch" "Camera Driveway" auto            # PoE back on
unifi ports cycle "Core Switch" "Camera Driveway" --yes         # power-cycle what the port powers
unifi ports set "Core Switch" 8 --name "Camera Porch" --profile IoT --poe auto
unifi ports set "Office Switch" 7 --network Trusted             # native network
unifi ports disable "Core Switch" Spare --yes
unifi ports enable "Core Switch" Spare
```

Before touching a port, check two fields:

- `uplink: true` means the port connects the switch itself to the network. Disabling it cuts the switch off for good; the CLI refuses without `--force`. Do not use `--force`.
- `connectedTo` names what hangs off the port. If it is another switch or an access point, everything behind it goes down too. Say so to the user.

### Clients and devices

```bash
unifi clients block <client> --yes          unifi clients unblock <client>
unifi clients reconnect <client>            # kicks a WiFi client so it re-associates
unifi devices locate <device>               unifi devices locate <device> --off
unifi devices restart <device> --yes        # everything behind it drops for 1-3 minutes
unifi devices upgrade <device> --yes        # restarts the device
unifi devices adopt <device>
```

Before restarting a device, run `unifi topology -o json` and tell the user what is downstream of it.

### Configuration objects

Subjects: `networks`, `wifi`, `firewall zones|policies|groups`, `acls`, `dns`, `ddns`, `traffic rules|routes|lists`, `port-profiles`, `port-forwards`, `routes`, `internet`, `vpn servers|clients|site-to-site`, `radius`, `known-clients`, `vouchers`, `settings`.

```bash
unifi networks describe IoT -o json                 # every field; paths are what --set takes
unifi networks set IoT --vlan 21 --dry-run          # typed flag
unifi networks set IoT --set ipv4Configuration.dhcpConfiguration.leaseTimeSeconds=86400 --dry-run
unifi wifi disable "Guest WiFi"
unifi dns create nvr.home.arpa --type A_RECORD --value 192.168.40.50
unifi firewall policies create "Block Guests to Servers" --action BLOCK --source Hotspot --destination Servers
```

- `--set path=value` sets any field; the value is parsed as YAML (`20` number, `true` boolean, `[a,b]` list). `--unset path` removes a field.
- `edit` opens an editor and will hang you. Use `set`, or the manifest workflow.
- `unifi settings` has keys instead of names (`unifi settings get -o json`), no create or delete, and typed shortcuts: `settings updates`, `settings cybersecure`, `settings ha`, `settings management`, each with `get` and `set --dry-run`.
- When two objects share a name the command fails and lists candidates with their IDs; pass the ID instead of the name.
- Kinds whose `api` is `internal` in `unifi resources get -o json` use undocumented controller fields (snake_case). Read an existing object before writing one; do not invent field names.

For more than two or three related changes, or anything the user wants reviewed or versioned, use the manifest workflow (`unifi export`, `unifi diff`, `unifi apply`) from the `unifi-config-as-code` skill.

## Commands that will hang you

| Do not run | Run instead |
| --- | --- |
| `unifi dashboard` | `unifi dashboard -o json` or `unifi dashboard --once` |
| `unifi topology --watch` | `unifi topology -o json` |
| `unifi shell` | `unifi shell -c "<command>"`, or the plain commands |
| `unifi login`, `unifi ctx use` (no argument) | ask the user |
| `unifi <subject> edit`, `unifi config edit` | `set --set ...`, `unifi config set` |
| `unifi events get --follow` | `unifi events get --since <duration>` |

## Exit codes and errors

| Code | Meaning |
| --- | --- |
| 0 | Success. An empty list is a success. |
| 1 | Failure. The message, advice and causes are on stderr as text. |
| 2 | `unifi diff` only: differences found. Not an error. |
| 130 | Interrupted. |

Errors are written for people and for you: read the advice lines, they usually name the fix.
On a failure nothing is printed to stdout, so never parse stdout after a non-zero exit (except `unifi diff` with code 2).

| Message starts with | Meaning | What to do |
| --- | --- | --- |
| `No client matches` / `matches 3 clients` | wrong or ambiguous name | list, then use the exact name, MAC or ID |
| `The filter refers to the unknown field` | filter typo | use a field from the list in the message |
| `This action needs confirmation` | destructive action without `--yes` | ask the user |
| `The API key is not allowed to do this` (403) | read-only key | tell the user; do not look for a workaround |
| `The controller rejected the API key` (401) | key invalid or expired | the user must run `unifi login` |
| `The TLS certificate ... is not trusted` | self-signed console certificate | the user must fix the context; see the `unifi-troubleshooting` skill |
| `cannot be reached` / `did not answer in time` / `refused the connection` | network path | run `unifi ctx describe`; report its output |
| `The controller is rate limiting requests` | too many calls | wait a minute; make fewer, broader calls |
| `The controller does not know "/..."` (404) | endpoint missing on this Network version | report it; the feature needs a newer UniFi Network |
| `is the uplink of` | you tried to disable an uplink port | stop; do not pass `--force` |

For connection and permission problems, and for network diagnosis recipes, load the `unifi-troubleshooting` skill.

## Recipes

**Which clients have weak WiFi signal?**

```bash
unifi clients get --wireless --filter 'signalDbm<-70' -o json \
  | jq -r 'sort_by(.signalDbm)[] | [.name, .signalDbm, .experience, .uplinkDeviceName, .band] | @tsv'
```

Report the access point too: several weak clients on one AP point at placement or channel, one weak client points at the client.

**Turn PoE off on a port**

```bash
unifi ports get "Core Switch" -o json | jq '.[] | select(.name | test("driveway"; "i"))'   # confirm the port, what it powers, that it is not an uplink
# show the user: device, port number and name, connectedTo, poeWatts; wait for approval
unifi --context home --site Default ports poe "Core Switch" "Camera Driveway" off --yes -o json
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
| `ctx` | `get`, `current`, `describe [--offline]`, `use <name>`, `set`, `rename`, `delete` |
| `sites` | `get`, `use <site>` |
| `consoles` | `get`, `describe` (cloud contexts only) |
| `clients` | `get`, `describe`, `block`, `unblock`, `reconnect`, `forget` |
| `devices` | `get`, `describe`, `restart`, `locate [--off]`, `upgrade [--all]`, `adopt`, `forget` |
| `ports` | `get`, `set`, `rename`, `enable`, `disable`, `poe <on\|off\|auto\|cycle>`, `cycle` |
| `events` | `get [--audit] [--since] [--severity] [--category]` |
| `users` | `get`, `describe` (read-only) |
| configuration subjects | `get`, `describe`, `create`, `set [--dry-run]`, `enable`, `disable`, `delete` |
| `settings` | `get`, `describe <key>`, `set <key> [--dry-run]`; shortcuts `updates`, `cybersecure`, `ha`, `management` |
| `resources` | `get [--api official\|internal]` |
| (no subject) | `export`, `diff`, `apply`, `dashboard -o json`, `topology -o json`, `version` |
