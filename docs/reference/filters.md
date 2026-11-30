---
title: Filter language
createTime: 2026/11/30 10:00:00
---

The `--filter` flag of the list commands takes an expression in a small filter language.
It works the same on `clients get`, `devices get`, `ports get`, `events get` and on `get` of every configuration subject.

```bash
unifi clients get --filter 'type=WIRELESS,signalDbm<-70'
unifi devices get --filter 'name^=ap,uptime<1d'
unifi networks get --filter 'vlanId>=20'
```

Quote the expression for your shell; `<` and `>` are redirections otherwise.
`--filter` has no short form: `-f` means `--filename` on `apply`, `diff` and `create`, and `--follow` on `events get`.
Shell completion offers the field names of a command and, once a field is typed, the operators.

## Grammar

```text
expression = term { separator term }
separator  = "," | "&&"
term       = field operator value | free-text
field      = name { "." name }
value      = bare text | "quoted" | 'quoted'
```

All terms must match.
There is no OR; run the command twice, or filter the JSON output with `jq`.
Space around terms, fields, operators and values is ignored, and an empty expression matches everything.

## Operators

| Operator | Meaning |
| --- | --- |
| `=`, `==` | Equal. Case-insensitive for text; numeric when both sides are numbers. |
| `!=` | Not equal. |
| `~` | Contains, as a case-insensitive substring. |
| `!~` | Does not contain. |
| `^=` | Starts with, case-insensitive. |
| `<`, `<=` | Less than, less than or equal. |
| `>`, `>=` | Greater than, greater than or equal. |

## Fields

A field is the JSON field name of the record, as `--output json` shows it.
Each command's `--help` lists its fields.

- Lookup ignores case as well as `-` and `_`: `rxBytes`, `rxbytes`, `rx_bytes` and `rx-bytes` name the same field.
- A dotted path descends into nested objects: `uplink.deviceName="Core Switch"`.
- When a path crosses a list, the term matches if any element matches. The negated operators (`!=`, `!~`) match if no element does. `radios.band=6GHz` finds access points with a 6 GHz radio.
- A field the record doesn't have behaves like empty text: `name=` matches it, `name!=x` matches it, comparisons don't.

For clients, devices, ports and events, an unknown field is an error that lists the valid ones.
For configuration subjects, fields are the object's own spec fields as `describe` shows them, plus `name` and `id`.
Those aren't checked against a list, so a misspelled field there matches nothing instead of failing.

## Values

Quote a value with single or double quotes when it contains a separator, an operator character, or leading or trailing space:

```bash
unifi events get --filter 'subject="Core Switch"'
unifi clients get --filter "name='Living Room, TV'"
```

There are no escape sequences; use the other kind of quote to embed one.
A quote character only opens a quoted value at the start of the value, so an apostrophe inside bare text needs no care.

### Numbers with units

Comparisons and equality understand numbers with a unit:

| Kind | Examples | Notes |
| --- | --- | --- |
| Plain numbers | `42`, `-3.5`, `1e6` | |
| Decimal sizes | `10K`, `10M`, `10G`, `10KB`, `1.5GB`, `2TB` | powers of 1000 |
| Binary sizes | `10KiB`, `10MiB`, `1.5GiB` | powers of 1024 |
| Rates | `100bps`, `100Kbps`, `100Mbps`, `1Gbps` | bits per second |
| Percent | `95%` | |
| Durations | `90s`, `5m`, `2h`, `1h30m`, `7d`, `2w` | |

Units are case-insensitive with one exception: a lowercase `m` is minutes (`5m`) and an uppercase `M` is mega (`5M`).

When neither side of a comparison is a number, the two are compared as case-insensitive text.
RFC 3339 timestamps order correctly that way: `connectedAt>=2026-03-14T08:00:00Z`.

## Free text

A term without an operator is free text.
It matches a record when any text field, at any depth, contains it, ignoring case:

```bash
unifi clients get --filter iphone          # name, hostname or vendor mentions "iphone"
unifi clients get --filter '"living room"'
unifi events get --filter 'roamed,subject~pixel'
```

## Examples

| Goal | Command |
| --- | --- |
| Wireless clients with a weak signal | `unifi clients get --filter 'type=WIRELESS,signalDbm<-70'` |
| Clients on a guest SSID | `unifi clients get --filter 'ssid~guest'` |
| Clients that downloaded more than 100 GB | `unifi clients get --filter 'txBytes>100GB'` |
| Clients on one switch | `unifi clients get --filter 'uplinkDeviceName="Core Switch"'` |
| Clients connected since a point in time | `unifi clients get --filter 'connectedAt>=2026-03-14'` |
| Switches under load | `unifi devices get --filter 'type=switch,cpuPercent>50'` |
| Devices on old firmware | `unifi devices get --filter 'version^=6.'` |
| Access points with a 6 GHz radio | `unifi devices get --filter 'radios.band=6GHz'` |
| PoE ports drawing more than 10 W | `unifi ports get --filter 'poeWatts>10'` |
| Linked ports below gigabit | `unifi ports get --filter 'speedMbps<1000,up=true'` |
| Disabled firewall policies | `unifi firewall policies get --filter 'enabled=false'` |
| DNS records pointing at one host | `unifi dns get --filter 'ipv4Address=192.168.40.10'` |

## Filters, shortcut flags and sorting

Shortcut flags such as `--wireless`, `--offline` or `--poe` combine with `--filter`; all of them must match.
`--sort` and `--limit` apply after filtering, so `--filter 'network=IoT' --sort usage --limit 5` is the five heaviest clients on the IoT network.
