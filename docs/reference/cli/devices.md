---
title: unifi devices
---

List, inspect, configure and operate gateways, switches and access points.

**Aliases:** `device`

## Commands

- [`unifi devices adopt`](#unifi-devices-adopt): Adopt a device that is waiting for adoption
- [`unifi devices describe`](#unifi-devices-describe): Show everything known about one device
- [`unifi devices edit`](#unifi-devices-edit): Edit a device in your editor
- [`unifi devices forget`](#unifi-devices-forget): Remove a device from the site
- [`unifi devices get`](#unifi-devices-get): List devices, or show one
- [`unifi devices locate`](#unifi-devices-locate): Blink the LED of devices to find them
- [`unifi devices restart`](#unifi-devices-restart): Restart one or more devices
- [`unifi devices set`](#unifi-devices-set): Change fields of a device
- [`unifi devices upgrade`](#unifi-devices-upgrade): Update the firmware of devices, or of every device with --all

## unifi devices adopt

Adopt a device that is waiting for adoption.

**Usage**

```text
unifi devices adopt <device> [flags]
```

Adopt a new device into the site. Devices waiting for adoption are
listed by `unifi devices get --pending`.

**Examples**

```sh
unifi devices get --pending
unifi devices adopt "USW Flex Mini"
unifi devices adopt 02:15:6d:00:01:20
```

**Flags**

| Flag | Description |
| --- | --- |
| `-y`, `--yes` | do not ask for confirmation |

## unifi devices describe

Show everything known about one device.

**Usage**

```text
unifi devices describe <device> [flags]
```

Show a device's identity, firmware, load and uplink.

Switches and gateways add their faceplate and the power their ports
deliver; access points add their radios.

**Examples**

```sh
unifi devices describe "Core Switch"
unifi devices describe "AP Living Room"
unifi devices describe 192.168.1.1 --output json
```

## unifi devices edit

Edit a device in your editor.

**Usage**

```text
unifi devices edit <name> [flags]
```

Open a device as a YAML manifest in your editor and apply it on save.

The editor is taken from $VISUAL, then $EDITOR, then `vi`. What you save
becomes the object's new state: removing a field removes it. Closing
without changes, or emptying the file, cancels the edit.

Secrets such as passphrases and keys are shown as `<redacted>`. Leave that
as it is to keep a secret, or type a new value over it to change it.

When the result is not a valid manifest or the controller rejects it,
your edits are kept in a file whose path is printed, so nothing is lost.

These are the fields `unifi export devices` writes: the name, IP settings,
ports, radios, LEDs and cellular backup. Ports are addressed by number, as
in `port_overrides.12.name`. Wrong IP settings can cut a device off from
the controller.

**Examples**

```sh
unifi devices edit "Core Switch"
unifi devices edit "Core Switch"   # with EDITOR="code --wait"
```

**Flags**

| Flag | Description |
| --- | --- |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `-y`, `--yes` | do not ask for confirmation |

## unifi devices forget

Remove a device from the site.

**Usage**

```text
unifi devices forget <device> [flags]
```

Remove a device from the site. The device is reset to its factory
defaults and has to be adopted again before it can be used, so the
command always asks for confirmation.

**Examples**

```sh
unifi devices forget "AP Garden"
unifi devices forget "AP Garden" --yes
```

**Flags**

| Flag | Description |
| --- | --- |
| `-y`, `--yes` | do not ask for confirmation |

## unifi devices get

List devices, or show one.

**Usage**

```text
unifi devices get [device] [flags]
```

**Aliases:** `list`, `ls`

List the gateways, switches and access points of the site.

A device whose firmware can be updated carries an arrow next to its
version; `--output wide` shows the version the update installs.

Narrow the list with the shortcut flags or with --filter, which takes a
filter expression such as `type == "switch" && cpuPercent > 50`.
Fields:

```text
clients         cpuPercent      id              ip              legacyId
mac             memoryPercent   model           name            ports
radios          rxBytes         rxRateBps       state           txBytes
txRateBps       type            upgradable      upgradeVersion  uplink
uptime          uptimeSeconds   version
```

`uptime` takes a duration, as in `uptime < 7d`; `uptimeSeconds` is the same
in plain seconds, as JSON and YAML output carry it.

**Examples**

```sh
unifi devices get
unifi devices get --type switch --output wide
unifi devices get --offline
unifi devices get --upgradable
unifi devices get --sort cpu --limit 3
unifi devices get --filter 'clients > 10'
unifi devices get --filter 'state == "ONLINE" && uptime < 7d'
unifi devices get "Core Switch" --output yaml
```

**Flags**

| Flag | Description |
| --- | --- |
| `--filter <string>` | filter expression, such as 'type == "switch" && cpuPercent \> 50' |
| `--limit <int>` | show at most this many devices |
| `--offline` | only devices that are offline |
| `--pending` | only devices waiting for adoption |
| `--reverse` | reverse the sort order |
| `--sort <string>` | sort key: name, type, ip, model, state, clients, uptime, cpu, memory, traffic |
| `--type <string>` | only devices of this type: gateway, switch, ap |
| `--upgradable` | only devices with a firmware update available |

## unifi devices locate

Blink the LED of devices to find them.

**Usage**

```text
unifi devices locate <device>... [flags]
```

Blink the LED of devices so that you can find them in a rack or on a
ceiling. The LED keeps blinking until you pass --off.

**Examples**

```sh
unifi devices locate "Office Switch"
unifi devices locate "Office Switch" "Core Switch"
unifi devices locate "Office Switch" --off
```

**Flags**

| Flag | Description |
| --- | --- |
| `--off` | stop blinking |
| `-y`, `--yes` | do not ask for confirmation |

## unifi devices restart

Restart one or more devices.

**Usage**

```text
unifi devices restart <device>... [flags]
```

Restart devices. Everything connected through a device loses its
connection until the device is back, which usually takes one to three
minutes, so restarting a device that is online asks for confirmation.
A device that is offline cannot be restarted from here.

**Examples**

```sh
unifi devices restart "AP Living Room"
unifi devices restart "AP Living Room" "AP Office" --yes
```

**Flags**

| Flag | Description |
| --- | --- |
| `-y`, `--yes` | do not ask for confirmation |

## unifi devices set

Change fields of a device.

**Usage**

```text
unifi devices set <name> [flags]
```

Change fields of a device and show what changed.

`--set path=value` sets any field; address nested fields with dots. Values
are read as YAML, so `20` is a number, `true` a boolean and `[a,b]` a list
(a list replaces the whole field). `--unset path` removes a field.
`--dry-run` shows the change without making it.

Find the field paths with `unifi devices get <name> --output yaml`.

These are the fields `unifi export devices` writes: the name, IP settings,
ports, radios, LEDs and cellular backup. Ports are addressed by number, as
in `port_overrides.12.name`. Wrong IP settings can cut a device off from
the controller.

**Examples**

```sh
unifi devices set "Core Switch" --set led_override=off
unifi devices set "Core Switch" --set <path>=<value> --dry-run
unifi devices set "Core Switch" --unset <path>
```

**Flags**

| Flag | Description |
| --- | --- |
| `--dry-run` | show what would change without changing it |
| `--force` | send fields that no object of the kind on this site has, instead of refusing them as typos |
| `--id <id>` | pick the object by its id, for objects that share a name |
| `--set <path=value>` | set a field: path=value, repeatable; the value is read as YAML, so numbers, booleans and lists like \[a,b\] work |
| `--set-stdin <path>` | set the field at this path to what arrives on standard input, for secrets; on a terminal it is asked for, masked |
| `--unset <path>` | clear a field by its path, repeatable: the controller's internal API keeps the key and stores an empty value |
| `-y`, `--yes` | do not ask for confirmation |

## unifi devices upgrade

Update the firmware of devices, or of every device with --all.

**Usage**

```text
unifi devices upgrade [device]... [flags]
```

Install the firmware update that is available for the named devices.
A device restarts while it updates, so everything connected through it
goes offline for a few minutes; updating a device that is online asks
for confirmation.

With --all every device that has an update is updated; the devices are
listed before you confirm. See what is waiting with
`unifi devices get --upgradable`.

Several devices are updated from the edge of the network inwards:
access points and the switches furthest from the gateway first, the
gateway last, so that no device loses its uplink in the middle of its
own update. A device that fails does not stop the others; the command
reports every device and exits with an error if one failed.

**Examples**

```sh
unifi devices get --upgradable
unifi devices upgrade "Office Switch"
unifi devices upgrade "Office Switch" "AP Office" --yes
unifi devices upgrade --all
unifi devices upgrade --all --yes
```

**Flags**

| Flag | Description |
| --- | --- |
| `--all` | update every device that has an update available |
| `-y`, `--yes` | do not ask for confirmation |

## Global flags

These flags are accepted by every command.

| Flag | Description |
| --- | --- |
| `--color-scheme <string>` | color scheme: auto, dark or light |
| `--context <string>` | context to use instead of the current one |
| `--no-cache` | ask the controller for everything instead of using cached answers |
| `-o`, `--output <string>` | output format: text, wide, json, yaml (table is another name for text) |
| `-s`, `--site <string>` | site to act on instead of the context's default site |
| `--theme <string>` | theme to render with instead of the configured one |
