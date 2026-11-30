---
title: Clients
createTime: 2026/11/30 10:00:00
---

The `clients` subject covers everything connected to the site: wired, wireless, guests and VPN users.
This guide shows how to find clients, inspect one, and block, unblock, reconnect or forget it.

## List clients

```console
$ unifi clients get --wireless --sort signal --limit 5
NAME               IP              CONNECTION   NETWORK  UPLINK          EXPERIENCE      DOWN        UP
Sonos Living Room  192.168.20.51   WiFi 2.4GHz  IoT      AP Living Room         99%  320 kbps    6 kbps
MacBook Air        192.168.10.104  WiFi 6GHz    Trusted  AP Office              99%  3.3 Mbps  870 kbps
Sonos Office       192.168.20.53   WiFi 2.4GHz  IoT      AP Office              98%  256 kbps    4 kbps
Pixel 9 Pro        192.168.10.101  WiFi 6GHz    Trusted  AP Living Room         98%  4.8 Mbps  620 kbps
ThinkPad X1        192.168.10.105  WiFi 5GHz    Trusted  AP Office              97%  640 kbps  210 kbps
```

The UPLINK column names the switch and port of a wired client (`Core Switch #26`) or the access point of a wireless one.
`--output wide` adds the MAC address, vendor, signal, total usage and connection time; it needs a wide terminal, because columns that don't fit are dropped from the right.

### Shortcut flags

| Flag | Keeps |
| --- | --- |
| `--wired`, `--wireless` | clients by connection type |
| `--guests` | clients on a guest network |
| `--blocked` | blocked clients, which are otherwise listed along with the rest |
| `--network <name>` | clients on one network |
| `--limit <n>` | the first n clients after sorting |

### Sorting

`--sort` takes one of `name`, `ip`, `network`, `type`, `experience`, `signal`, `down`, `up`, `usage` or `connected`, and `--reverse` flips the order.
The numeric keys sort highest first, so `--sort usage --limit 10` is the top ten by total traffic and `--sort signal` starts with the strongest signal.

### Filters

`--filter` takes comma-separated terms that must all match.
A term is either `field operator value` or a bare word that matches any text field.

```console
$ unifi clients get --filter 'signalDbm<-70'
NAME                IP             CONNECTION   NETWORK  UPLINK           EXPERIENCE   DOWN      UP
Shelly Plug Dryer   192.168.20.61  WiFi 2.4GHz  IoT      AP Hallway Mesh         84%  0 bps  1 kbps
Shelly Plug Washer  192.168.20.60  WiFi 2.4GHz  IoT      AP Hallway Mesh         86%  0 bps  1 kbps
Smart Meter Reader  192.168.20.65  WiFi 2.4GHz  IoT      AP Living Room          79%  0 bps  2 kbps
Weather Station     192.168.20.62  WiFi 2.4GHz  IoT      AP Living Room          71%  0 bps  1 kbps
```

More examples:

```bash
unifi clients get --filter 'vendor~apple,type=WIRELESS'   # Apple devices on WiFi
unifi clients get --filter 'experience<80'                # clients having a bad time
unifi clients get --filter 'uplinkDeviceName="Core Switch"'
unifi clients get --filter 'txRateBps>20Mbps'             # downloading at more than 20 Mbit/s
unifi clients get --filter sonos                          # a bare word matches any text field
```

The fields are the JSON field names of a client: `band`, `blocked`, `channel`, `connectedAt`, `experience`, `guest`, `hostname`, `id`, `ip`, `mac`, `name`, `network`, `online`, `rxBytes`, `rxRateBps`, `signalDbm`, `ssid`, `txBytes`, `txRateBps`, `type`, `uplinkDeviceMac`, `uplinkDeviceName`, `uplinkPortIdx`, `vendor` and `vlan`.
A typo in a field name fails with the list of valid fields instead of silently matching nothing.

One thing trips people up: `tx` and `rx` are counted from the network's side.
`txRateBps` and `txBytes` are what the network sends to the client, which the table shows as DOWN; `rxRateBps` is the client's upload.

The [filter reference](../reference/filters.md) documents the operators and units.

## Show one client

`unifi clients get <client>` with an argument shows one client as a table row, and `describe` shows everything known about it.
A client answers to its name, hostname, MAC address, IP address or ID.
A partial name works as long as it matches one client; `unifi clients get sonos` fails in the demo site and lists the three Sonos speakers it could mean.

```console
$ unifi clients describe nas
NAS  ● Online

Identity
Hostname    nas
MAC         02:df:25:61:cc:b4
Vendor      Synology
Guest       no

Network
IP          192.168.40.10
Network     Servers
VLAN        40
Connected   301d ago

Connection
Type        WIRED
Switch      Core Switch
Port        26
Experience  100%

Traffic
Download    38.4 Mbps
Upload      4.2 Mbps
Downloaded  1.7 TB
Uploaded    849 GB
```

A wireless client shows its access point, SSID, band, channel and signal in the Connection section instead.

## Get data out

```bash
unifi clients get --output json | jq -r '.[] | select(.type == "WIRELESS") | [.name, .signalDbm] | @tsv'
unifi clients get nas --output json | jq .ip
```

A list prints a JSON array, and a single client prints one object.

## Act on a client

```console
$ unifi clients block "Guest-iPhone" --yes
✓ Blocked Guest-iPhone.
$ unifi clients unblock "Guest-iPhone"
✓ Unblocked Guest-iPhone.
$ unifi clients reconnect "iPad Air"
✓ Asked iPad Air to reconnect.
```

| Verb | Effect | Asks first |
| --- | --- | --- |
| `block` | Keeps the client off the network until you unblock it | yes |
| `unblock` | Lets a blocked client back on | no |
| `reconnect` | Disconnects a wireless client so that it associates again, often with a better access point | no |
| `forget` | Removes the client and its history from the controller | yes |

`block` and `forget` ask for confirmation on a terminal.
Without a terminal they fail unless you pass `--yes`, so a script never blocks a device by accident.

VPN clients have no MAC address and can't be blocked this way; disable their VPN user instead.

## Give a client a name or a fixed address

Aliases, fixed IP addresses and notes belong to the client's record on the controller, which the `known-clients` subject manages by MAC address:

```bash
unifi known-clients get
unifi known-clients set 02:df:25:61:cc:b4 --alias NAS --fixed-ip 192.168.40.10
unifi known-clients set 02:df:25:61:cc:b4 --note "Synology in the rack, bay 2"
```

`known-clients` is a configuration subject like `networks`, so it also has `describe`, `create`, `edit` and `delete`, and its objects can be exported and applied as `KnownClient` manifests.
See [Settings](settings.md) for how those verbs work.
