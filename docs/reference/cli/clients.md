---
title: unifi clients
---

List, inspect and manage connected clients.

**Aliases:** `client`

## Commands

- [`unifi clients block`](#unifi-clients-block): Block a client from the network
- [`unifi clients describe`](#unifi-clients-describe): Show everything known about one client
- [`unifi clients forget`](#unifi-clients-forget): Forget a client and its history
- [`unifi clients get`](#unifi-clients-get): List connected clients, or show one
- [`unifi clients reconnect`](#unifi-clients-reconnect): Disconnect a client so that it reconnects
- [`unifi clients unblock`](#unifi-clients-unblock): Let a blocked client back on the network

## unifi clients block

Block a client from the network.

**Usage**

```text
unifi clients block <client> [flags]
```

**Examples**

```sh
unifi clients block "Living Room TV"
```

**Flags**

| Flag | Description |
| --- | --- |
| `-y`, `--yes` | do not ask for confirmation |

## unifi clients describe

Show everything known about one client.

**Usage**

```text
unifi clients describe <client> [flags]
```

**Examples**

```sh
unifi clients describe nas
unifi clients describe aa:bb:cc:dd:ee:ff --output json
```

## unifi clients forget

Forget a client and its history.

**Usage**

```text
unifi clients forget <client> [flags]
```

**Examples**

```sh
unifi clients forget "Living Room TV"
```

**Flags**

| Flag | Description |
| --- | --- |
| `-y`, `--yes` | do not ask for confirmation |

## unifi clients get

List connected clients, or show one.

**Usage**

```text
unifi clients get [client] [flags]
```

**Aliases:** `list`, `ls`

List the clients connected to the site.

Narrow the list with the shortcut flags or with --filter, which takes
comma-separated terms such as `type=WIRELESS,signalDbm<-70` or a bare word
that matches any text field. Fields: band, blocked, channel, connectedAt, experience, guest, hostname, id, ip, mac, name, network, online, rxBytes, rxRateBps, signalDbm, ssid, txBytes, txRateBps, type, uplinkDeviceMac, uplinkDeviceName, uplinkPortIdx, vendor, vlan.

**Examples**

```sh
unifi clients get
unifi clients get --wireless --sort signal
unifi clients get --network IoT --output wide
unifi clients get --filter 'experience<60'
unifi clients get --sort usage --limit 10
unifi clients get macbook --output yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--blocked` | only blocked clients |
| `-f`, `--filter <string>` | filter expression, such as 'type=WIRELESS,signalDbm\<-70' |
| `--guests` | only guests |
| `--limit <int>` | show at most this many clients |
| `--network <string>` | only clients on this network |
| `--reverse` | reverse the sort order |
| `--sort <string>` | sort key: name, ip, network, type, experience, signal, down, up, usage, connected |
| `--wired` | only wired clients |
| `--wireless` | only wireless clients |

## unifi clients reconnect

Disconnect a client so that it reconnects.

**Usage**

```text
unifi clients reconnect <client> [flags]
```

**Examples**

```sh
unifi clients reconnect "Living Room TV"
```

## unifi clients unblock

Let a blocked client back on the network.

**Usage**

```text
unifi clients unblock <client> [flags]
```

**Examples**

```sh
unifi clients unblock "Living Room TV"
```

## Global flags

These flags are accepted by every command.

| Flag | Description |
| --- | --- |
| `--color-scheme <string>` | color scheme: auto, dark or light |
| `--context <string>` | context to use instead of the current one |
| `-o`, `--output <string>` | output format: text, wide, json, yaml |
| `-s`, `--site <string>` | site to act on instead of the context's default site |
| `--theme <string>` | theme to render with instead of the configured one |
