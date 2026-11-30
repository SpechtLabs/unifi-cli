---
title: Switch ports
createTime: 2026/11/30 10:00:00
---

The `ports` subject manages the ports of switches and gateways by name.
You name the device and the port the way you named them in the UniFi application, so the camera on the driveway is `"Core Switch" "Camera Driveway"` and you never look up a port number or a device ID.

::: cast src=/casts/ports.cast title="Faceplate, rename, PoE off and on, power cycle" rows=44
:::

The faceplate of a switch, a rename, PoE off and back on, and a power cycle of two ports, all by name.

## Address a port

Every `ports` command takes the device first and the port second.

- A device answers to its name, MAC address or IP address.
- A port answers to its name or its number: `NAS` and `26` are the same port on the demo's Core Switch.
- Verbs that act on several ports take lists and ranges: `5,6,7`, `9-12`, or a mix such as `1-4,NAS`.

Quote names that contain spaces.
Shell completion fills in device and port names from the controller, which saves the quoting.

## See the ports

Without arguments, `unifi ports get` draws every switch and gateway as its faceplate.
With a device, a table of its ports follows the faceplate:

```console
$ unifi ports get "Garage Switch"
╭─ Garage Switch ────────────── 4/8 up · PoE 4.4 W ─╮
│ 1  2  3  4  5  6  7  8                            │
│ □  ■ϟ □  □  ■  ■  ×  ■↑                           │
│                                                   │
│ ■ 1G  ■ 100M  □ down  × disabled  ϟ PoE  ↑ uplink │
╰───────────────────────────────────────────────────╯

#  NAME           STATUS     SPEED  POE         PROFILE  NETWORK  CONNECTED TO       DOWN        UP
1  AP Garden      down           -  auto        Trunk    Default  -                     -         -
2  Camera Garage  up        100 FE  auto 4.4 W  IoT      IoT      Camera Garage   33 kbps  2.3 Mbps
3  Port 3         down           -  auto        All      Default  -                     -         -
4  Port 4         down           -  auto        All      Default  -                     -         -
5  Wallbox        up        100 FE  -           IoT      IoT      Wallbox          1 kbps    2 kbps
6  Garage Door    up        100 FE  -           IoT      IoT      Garage Door      1 kbps    1 kbps
7  Old Printer    disabled       -  -           All      Default  -                     -         -
8  Uplink Core    up ↑       1 GbE  -           Trunk    Default  -              2.3 Mbps   35 kbps
```

### Read the faceplate

The faceplate mirrors the physical layout: two-row switches are drawn in two rows with odd ports on top, and SFP cages sit apart on the right.

| Glyph | Meaning |
| --- | --- |
| `■` | Link up. In a color terminal the color tells the speed, and the legend below the ports lists the speeds present. |
| `□` | No link |
| `×` | Port disabled |
| `ϟ` | The port delivers PoE power |
| `↑` | The device's uplink |

The header carries the totals: ports up, and the PoE power the device delivers.

### Narrow the list

```bash
unifi ports get "Core Switch" --poe          # ports that deliver power
unifi ports get "Core Switch" --down         # ports without link
unifi ports get --up --output json           # every linked port of every device
unifi ports get --filter 'speedMbps<1000,up=true'   # links slower than gigabit
unifi ports get --filter 'profile=IoT'
```

Filter fields are `connectedTo`, `connector`, `enabled`, `fullDuplex`, `idx`, `maxSpeedMbps`, `name`, `nativeNetwork`, `poeActive`, `poeCapable`, `poeMode`, `poeWatts`, `profile`, `rxBytes`, `rxRateBps`, `speedMbps`, `txBytes`, `txRateBps`, `up` and `uplink`.

The `speedMbps<1000` filter is a quick way to find a bad cable: a gigabit device that negotiated 100 Mbit/s usually has a damaged pair.

### One port in full

```console
$ unifi ports get "Core Switch" NAS
NAS  port 26 of Core Switch  ● up

Port                                        Link
Number          26                          Status     up
Connector       SFP+                        Enabled    yes
Profile         All                         Speed      10 GbE
Native network  Servers                     Max speed  10 GbE
Connected to    NAS                         Duplex     full

Power over Ethernet                         Traffic
Capable         no                          Down       38.4 Mbps
                                            Up         4.2 Mbps
                                            Sent       1.7 TB
                                            Received   849 GB
```

## Control PoE

```console
$ unifi ports poe "Core Switch" "Camera Driveway" off --yes
✓ Turned PoE off on port 10 "Camera Driveway" of Core Switch.
$ unifi ports poe "Core Switch" 10 auto
✓ Turned PoE on (auto) on port 10 "Camera Driveway" of Core Switch.
```

The last argument is the action:

| Action | Effect |
| --- | --- |
| `on`, `auto` | Supply power when a PoE device asks for it |
| `off` | Stop supplying power |
| `cycle` | Cut the power for a moment, which restarts the powered device |

Cutting power to a port that is powering something asks for confirmation, because the camera, phone or access point behind it goes dark.
Turning power on doesn't ask.

Power-cycling is common enough to have its own verb, and it takes ranges like the others:

```console
$ unifi ports cycle "Core Switch" 9-10 --yes
✓ Power-cycled ports 9-10 of Core Switch.
  → The powered device needs a minute to boot.
```

To see where the power goes before you cut any of it, `unifi ports get <device> --poe` lists the delivering ports with their draw in watts.

## Change a port

`unifi ports set` changes one port; pass a flag for everything that should change, and whatever you leave out stays as it is.

```console
$ unifi ports set "Core Switch" 8 --name "Camera Porch" --profile IoT
✓ Renamed port 8 on Core Switch to "Camera Porch".
  Assigned the port profile "IoT" to port 8 on Core Switch.
```

| Flag | Changes |
| --- | --- |
| `--name <name>` | The port's name |
| `--profile <profile>` | The port profile; list them with `unifi port-profiles get` |
| `--network <network>` | The native (untagged) network |
| `--poe <mode>` | The PoE mode: `auto`, `off`, `passthrough` or `24v` |
| `--enable`, `--disable` | Whether the port is on |

`unifi ports rename "Core Switch" 5 Printer` is the short form of `set --name`.

A port profile bundles the native network, the tagged networks, PoE and isolation, and it's the better tool when several ports should behave the same.
Create profiles with `unifi port-profiles create`; the [settings guide](settings.md) covers that subject.

## Turn ports off and on

```bash
unifi ports disable "Core Switch" Spare
unifi ports disable "Core Switch" 20-24 --yes
unifi ports enable "Garage Switch" "Old Printer"
```

Disabling asks for confirmation, since whatever is plugged in goes offline.

### The uplink guard

Disabling the port a device reaches the network through cuts the device off from its controller, and then nobody can turn the port back on remotely.
unifi-cli refuses:

```console
$ unifi ports disable "Core Switch" 25 --yes
✗ Port 25 "Uplink UDM" is the uplink of "Core Switch", so the command would cut the device off from
  the network.

  Advice:
    • Once the uplink is down the controller cannot reach "Core Switch" to turn it back on; someone
      has to do that on site.
    • Pass `--force` if you really want to disable the uplink.
```

`--yes` doesn't override this; only `--force` does.
The guard covers `ports disable` and `ports set --disable`.
It doesn't cover a port that carries another switch's uplink: disabling port 18 of Core Switch takes Office Switch offline, and the confirmation prompt is the only thing between you and that.

## Script it

Every `ports` command prints JSON with `--output json`, including the ones that change something.
`unifi ports get <device>` prints an array of ports; without a device it prints one object per device, each with `device`, `mac`, `model` and its `ports`.

```console
$ unifi ports poe "Core Switch" "Camera Driveway" off --yes --output json
{
  "status": "ok",
  "device": "Core Switch",
  "ports": [
    10
  ],
  "changes": [
    "Turned PoE off on port 10 \"Camera Driveway\" of Core Switch."
  ]
}
```

A nightly job that power-cycles every camera port could look like this:

```bash
#!/usr/bin/env bash
set -euo pipefail

unifi --context home ports get "Core Switch" --poe --output json \
  | jq -r '.[] | select(.profile == "IoT") | .idx' \
  | paste -sd, - \
  | xargs -I{} unifi --context home ports cycle "Core Switch" {} --yes
```

Port changes go through the controller's internal API, because the official API offers the power-cycle action only.
They are verified against the mock controller, not yet against hardware, so try a change on a spare port first.

## The same thing in the shell

If you've configured switches on a serial console, `unifi shell` may feel more natural for port work:

```text
demo/Default> configure terminal
demo/Default(config)# interface "Core Switch" 8
demo/Default(config-if:Core Switch/Port 8)# description Camera Porch
demo/Default(config-if:Core Switch/Camera Porch)# poe auto
```

See the [shell guide](shell.md).
