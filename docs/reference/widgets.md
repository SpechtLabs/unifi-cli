---
title: Dashboard widgets
createTime: 2026/11/30 10:00:00
---

This is the catalog of widget types for `preferences.dashboard` and for `unifi dashboard --widget`.
`unifi dashboard --list-widgets` prints the same catalog from the binary, and `--list-widgets --output json` prints it as data.

A widget entry in the configuration looks like this:

```yaml
- type: top-clients      # required
  title: Heaviest clients
  span: 2
  options:
    limit: 8
    by: usage
```

`title` and `span` work on every widget; `options` are per type and listed below.
The [dashboard guide](../guides/dashboard.md#customize-the-layout) explains rows, spans and heights.

## Overview

| Type | Default title | Options |
| --- | --- | --- |
| [`health`](#health) | Health | |
| [`internet`](#internet) | Internet | |
| [`isp`](#isp) | ISP | |
| [`wans`](#wans) | WANs | |
| [`traffic`](#traffic) | Traffic | `range` |
| [`clients`](#clients) | Clients | |
| [`top-clients`](#top-clients) | Top Clients | `limit`, `by` |
| [`top-aps`](#top-aps) | Top Access Points | `limit` |
| [`top-apps`](#top-apps) | Top Applications | `limit` |
| [`networks`](#networks) | Networks | `limit` |
| [`wifi-experience`](#wifi-experience) | WiFi Experience | |
| [`air-view`](#air-view) | Air View | |
| [`devices`](#devices) | Devices | |
| [`ports`](#ports) | Ports | `device` |
| [`poe`](#poe) | PoE | |
| [`events`](#events) | Events | `limit`, `category`, `time`, `offset` |
| [`text`](#text) | Notes | `content`, `tone` |

## Connectivity

### health

State of every subsystem (Internet, WAN, LAN, WiFi, VPN) with device and client counts.
The panel's corner counts the subsystems that are degraded.
No options.

### internet

The active WAN: ISP, public IP, latency, packet loss, uptime, the last speed test and current throughput.
The footer says whether a failover uplink is ready.
No options.

### isp

ISP connectivity over 24 hours: a latency graph with uptime and packet loss.
Cloud contexts use Site Manager metrics; local contexts use the gateway's measurements.
No options.

### wans

All internet connections in a table, with their failover state, latency, loss, uptime and throughput.
Use it instead of `internet` on sites with more than one uplink.
No options.

## Traffic and clients

### traffic

The site's throughput as a mirrored area graph: download above the baseline, upload below, with peak and average in the footer.

| Option | Default | Values |
| --- | --- | --- |
| `range` | `24h` | `24h` for the controller's history, `live` for the samples since the dashboard opened |

### clients

Connected clients over 24 hours as a graph, with the breakdown into wired, WiFi, guest and VPN clients below it.
No options.

### top-clients

Clients ranked by current throughput or by total usage.

| Option | Default | Values |
| --- | --- | --- |
| `limit` | `5` | number of clients shown |
| `by` | `rate` | `rate` ranks by current throughput, `usage` by total traffic |

### top-aps

Access points ranked by connected clients, with their WiFi experience.

| Option | Default | Values |
| --- | --- | --- |
| `limit` | `5` | number of access points shown |

### top-apps

Applications ranked by traffic, as identified by the gateway's traffic inspection.
It stays empty when traffic identification is off on the gateway.

| Option | Default | Values |
| --- | --- | --- |
| `limit` | `5` | number of applications shown |

### networks

Clients per network, with the VLAN ID.

| Option | Default | Values |
| --- | --- | --- |
| `limit` | `0` | number of networks shown; `0` shows all |

## WiFi

### wifi-experience

Distribution of the wireless clients' experience scores across four bands: excellent, good, fair and poor.
No options.

### air-view

Channel utilization as a heatmap: one row per access point, one column per band, each cell labeled with the channel.
The footer names the busiest channel.
No options.

## Devices

### devices

A compact device table: state, name, uptime, clients, and meters for CPU and memory.
The footer counts available firmware updates.
No options.

### ports

The faceplate of one switch or gateway, every port colored by link speed, with PoE and uplink marks.

| Option | Default | Values |
| --- | --- | --- |
| `device` | the switch with the most ports | name of the switch or gateway to show |

Add the widget several times with different `device` options to see several switches.

### poe

PoE power delivered per switch, as bars relative to the switch that delivers the most.
No options.

## Events and notes

### events

Recent events with severity marks, newest first.

| Option | Default | Values |
| --- | --- | --- |
| `limit` | `0` | number of events shown; `0` fills the panel |
| `category` | all | one of `device`, `client`, `security`, `admin`, `update`, `system` |
| `time` | `relative` | `relative` shows ages such as 5m ago, `absolute` the date and time |
| `offset` | `0` | number of newest events to skip, to continue a list in a second panel |

### text

Static text from the configuration, for notes and headings.
Line breaks are kept and long lines wrap.

| Option | Default | Values |
| --- | --- | --- |
| `content` | a hint to set it | the text to show |
| `tone` | `text` | color of the text: `text`, `muted`, `primary`, `secondary`, `success`, `warning`, `danger` or `info` |

## Unknown types

A widget entry with a type that doesn't exist renders as a panel that names the mistake and suggests the closest valid type.
The rest of the dashboard is unaffected.
`unifi dashboard --widget <type>` with an unknown type fails with the list of valid types.
