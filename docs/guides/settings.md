---
title: Settings
createTime: 2026/11/30 10:00:00
---

Everything you configure under Settings in the UniFi application is a configuration subject in unifi-cli: networks, WiFi, firewall, VPN, DNS, port profiles and more.
They all share one set of verbs, so this guide explains the verbs once and then walks through the subjects.

## The subjects

| Subject | Manages | Kind | API |
| --- | --- | --- | --- |
| `networks` | Networks and VLANs | `Network` | official |
| `wifi` | WiFi networks (SSIDs) | `WifiBroadcast` | official |
| `firewall zones` | Firewall zones | `FirewallZone` | official |
| `firewall policies` | Zone-based firewall policies | `FirewallPolicy` | official |
| `firewall groups` | Legacy address and port groups | `FirewallGroup` | internal |
| `acls` | Switch ACL rules | `ACLRule` | official |
| `dns` | Local DNS records and forward domains | `DNSPolicy` | official |
| `traffic lists` | Port and IP address matching lists | `TrafficMatchingList` | official |
| `traffic rules` | Traffic rules of the policy engine | `TrafficRule` | internal |
| `traffic routes` | Policy-based routes | `TrafficRoute` | internal |
| `vouchers` | Hotspot vouchers | `Voucher` | official |
| `port-profiles` | Switch port profiles | `PortProfile` | internal |
| `port-forwards` | Port forwarding rules | `PortForward` | internal |
| `routes` | Static routes | `StaticRoute` | internal |
| `internet` | Internet (WAN) connections | `Internet` | internal |
| `vpn servers` | WireGuard, OpenVPN and L2TP servers | `VPNServer` | internal |
| `vpn clients` | VPN client tunnels | `VPNClient` | internal |
| `vpn site-to-site` | Site-to-site tunnels | `SiteToSiteVPN` | internal |
| `radius` | RADIUS profiles | `RadiusProfile` | internal |
| `ddns` | Dynamic DNS entries | `DynamicDNS` | internal |
| `known-clients` | Client aliases, fixed IPs and notes | `KnownClient` | internal |
| `settings` | Controller and site settings | `Setting` | internal |

`unifi resources get` prints this table from the binary, and `--output wide` adds the API path of each kind.

The API column matters.
Kinds served by the official Network Integration API have documented, versioned fields in camelCase.
Kinds served by the controller's internal API use the controller's own snake_case field names, and Ubiquiti can change those between Network versions without notice.
unifi-cli passes the fields through as they are, so a new field shows up without a new release, and a renamed field needs a change in your scripts and manifests.

## The shared verbs

The examples use `networks`; every subject in the table works the same way.

### get and describe

```console
$ unifi networks get
NAME        VLAN  MANAGEMENT  SUBNET           ENABLED
Default     1     GATEWAY     192.168.1.1/24   yes
Guest       30    GATEWAY     192.168.30.1/24  yes
IoT         20    GATEWAY     192.168.20.1/24  yes
Management  99    GATEWAY     192.168.99.1/24  yes
Servers     40    GATEWAY     192.168.40.1/24  yes
Trusted     10    GATEWAY     192.168.10.1/24  yes
```

`--output wide` adds columns and the object IDs.
`--filter` and `--sort` work on the object's own field paths, such as `--filter 'vlanId>=20'` or `--filter 'enabled=true,name~guest'`.

`describe` shows every field of one object, labeled with the path you'd pass to `--set`:

```console
$ unifi networks describe IoT
IoT   Network

Site                          Default
ID                            58aa7221-fd83-4c68-afe4-d7f9a7cd00cf

Spec
cellularBackupEnabled         true
default                       false
enabled                       true
internetAccessEnabled         true
isolationEnabled              true
management                    GATEWAY
mdnsForwardingEnabled         false
vlanId                        20
zoneId                        9f659c37-d8d2-4170-adf5-113ff3cc0e10

ipv4Configuration
autoScaleEnabled              false
hostIpAddress                 192.168.20.1
prefixLength                  24

ipv4Configuration.dhcpConfiguration
domainName                    iot.home.arpa
ipAddressRange.start          192.168.20.100
ipAddressRange.stop           192.168.20.254
leaseTimeSeconds              43200
mode                          SERVER
pingConflictDetectionEnabled  true

Status
metadata.configurable         true
metadata.origin               USER_DEFINED
```

`unifi networks get IoT --output yaml` prints the same object as a manifest, which is the quickest way to a valid spec for `create -f` or `unifi apply`.

### create

```console
$ unifi networks create Lab --vlan 50 --subnet 192.168.50.0/24 --gateway 192.168.50.1
✓ Created the network "Lab".
  → Inspect it with `unifi networks describe Lab`.
```

Each subject has typed flags for its most common fields.
For everything else there are two generic ways in, and they combine:

- `--set path=value` sets any field (see [field paths and values](#field-paths-and-values)).
- `-f <file>` reads a manifest or a bare spec; `-f -` reads standard input. Flags are applied on top of the file.

```bash
unifi networks get IoT --output yaml > lab.yaml   # start from an existing object
$EDITOR lab.yaml
unifi networks create Lab -f lab.yaml --vlan 50
```

### set

`set` changes the fields you name and leaves the rest alone, then shows what changed.
`--dry-run` shows the change without making it:

```console
$ unifi networks set IoT --vlan 21 --dry-run
● Would update the network "IoT" (dry run):
  ~ vlanId: 20 → 21
```

`--unset path` removes a field.

### edit

```bash
unifi networks edit IoT
```

`edit` opens the object as a YAML manifest in `$VISUAL`, then `$EDITOR`, then `vi`, and applies what you save.
What you save becomes the object's new state, so deleting a line removes that field.
Closing without changes or emptying the file cancels.
If the result isn't valid or the controller rejects it, your text is kept in a file whose path is printed.

### enable and disable

```bash
unifi firewall policies disable "Block IoT to Servers"
unifi firewall policies enable "Block IoT to Servers"
```

These are shortcuts for `set --set enabled=false` and `enabled=true`, and exist on the subjects whose objects can be switched off: networks, WiFi, firewall policies, ACLs, DNS, port forwards, routes, traffic rules and routes, and the three VPN subjects.

### delete

```bash
unifi networks delete Lab
unifi networks delete Lab Old-Lab --yes
```

Every name is checked before anything is deleted, so a typo in the second name deletes nothing.
Deleting asks for confirmation; scripts pass `--yes`.

## Field paths and values

```text
--set <path>=<value>
```

The path addresses a field with dots: `ipv4Configuration.dhcpConfiguration.leaseTimeSeconds`.
The value is read as YAML, which gives you types without extra syntax:

| You write | The field becomes |
| --- | --- |
| `--set vlanId=20` | the number 20 |
| `--set enabled=true` | a boolean |
| `--set name=Lab` | text |
| `--set 'dns=[1.1.1.1,9.9.9.9]'` | a list, which replaces the whole field |
| `--set 'items=[{type: PORT_NUMBER, value: 443}]'` | a list of objects |
| `--set 'code="0042"'` | text that would otherwise read as a number |

Repeat `--set` to change several fields in one request.
Field paths are exactly the labels `describe` prints, so copy them from there.

## Names that aren't unique

The controller allows two objects with the same name, and system-defined firewall policies use that: the demo site has three policies called "Allow All Traffic".
unifi-cli refuses to guess and lists the candidates with what tells them apart:

```console
$ unifi firewall policies describe "Allow All Traffic"
✗ 3 firewall policies on site "Default" are named "Allow All Traffic".

  Advice:
    • Candidate: source.zoneId=Internal, destination.zoneId=External, id=beb28758-5ef0-4679-a332-
      be857fcd3782.
```

Pass the ID instead of the name to pick one.

## Secrets

WiFi passphrases, RADIUS secrets, VPN keys and device SSH passwords read `<redacted>` wherever unifi-cli prints an object: in `describe`, in `--output yaml` and `json`, and in diffs.
Tables never show them.

```console
$ unifi wifi get Lab --output yaml | grep passphrase
    passphrase: <redacted>
$ unifi wifi get Lab --output yaml --show-secrets | grep passphrase
    passphrase: hunter2hunter2
```

`--show-secrets` on `get` prints the real values.
They then sit in your terminal's scrollback and in any file you redirect to, so use it deliberately.

To set a secret, pass it with `--set` or, better, use `edit` so that it doesn't land in your shell history:

```bash
unifi wifi create Lab --network Servers --security WPA2_PERSONAL \
  --set securityConfiguration.passphrase="$(pass show wifi/lab)"
```

## Subject by subject

### Networks

`unifi networks` manages the LANs and VLANs with their subnet, DHCP server and isolation.
A network is the layer-3 side of a VLAN; WiFi broadcasts, port profiles and firewall zones refer to networks, so create the network first.

```bash
unifi networks create IoT --vlan 20 --subnet 192.168.20.0/24 --gateway 192.168.20.1 --isolated
unifi networks set IoT --set ipv4Configuration.dhcpConfiguration.leaseTimeSeconds=86400
```

### WiFi

```console
$ unifi wifi get
NAME             TYPE      SECURITY       NETWORK  ENABLED
Nordlicht        STANDARD  WPA3_PERSONAL  Trusted  yes
Nordlicht Guest  STANDARD  OPEN           Guest    yes
Nordlicht IoT    STANDARD  WPA2_PERSONAL  IoT      yes
```

Typed flags: `--network`, `--security` (`OPEN`, `WPA2_PERSONAL`, `WPA3_PERSONAL`, `WPA2_WPA3_PERSONAL`, `WPA2_ENTERPRISE`, `WPA3_ENTERPRISE`), `--hidden`, `--client-isolation`, `--band-steering` and `--enabled`.
`--network` takes the network's name and stores its ID.

```bash
unifi wifi disable "Nordlicht Guest"          # stop broadcasting, keep the configuration
unifi wifi set "Nordlicht IoT" --hidden
```

### Firewall

The zone-based firewall has two parts.
Zones group networks; policies say what may flow from one zone to another.

```console
$ unifi firewall zones get
NAME      NETWORKS
DMZ       -
External  -
Gateway   -
Hotspot   Guest
Internal  Default, Trusted, Management
IoT       IoT
Servers   Servers
VPN       -
```

```bash
unifi firewall zones set IoT --networks IoT,Cameras
unifi firewall policies create "Block Guests to Servers" \
  --action BLOCK --source Hotspot --destination Servers --logging
unifi firewall policies get --sort source
```

`--source` and `--destination` take zone names.
Anything finer than zone to zone (ports, addresses, schedules) goes through `--set` or `edit`; create one such policy in the web interface and look at it with `--output yaml` to see the shape.

`unifi firewall groups` manages the legacy address and port groups (`--type address-group|ipv6-address-group|port-group`, `--members`), which port forwards and older rule sets refer to.

### VPN

```console
$ unifi vpn servers get
NAME            TYPE              SUBNET           PORT   ENABLED
OpenVPN Legacy  openvpn-server    192.168.61.1/24  1194   no
WireGuard       wireguard-server  192.168.60.1/24  51820  yes
```

Three subjects share the `vpn` parent: `vpn servers` (remote-access servers), `vpn clients` (tunnels the gateway dials out on) and `vpn site-to-site`.
All three are served by the internal API from the same collection as networks, and their specs carry keys and pre-shared secrets, so prefer `edit` over long `--set` lines.

```bash
unifi vpn servers disable "OpenVPN Legacy"
unifi vpn site-to-site describe "Lake House"
```

### Internet

`unifi internet` (alias `wan`) manages the WAN connections: how each gets its address (`--type dhcp|static|pppoe`), its DNS servers (`--dns`, `--dns2`) and its role among several uplinks (`--load-balance failover-only|weighted`).

```console
$ unifi internet get
NAME             TYPE   GROUP
LTE Backup       dhcp   WAN2
Nordlicht Fiber  pppoe  WAN
```

A wrong WAN setting takes the site offline, and with a cloud context it takes your access to the console with it.
Change these from a local context, on site.

### DNS

`unifi dns` manages local DNS records and forward domains.
The argument is the domain:

```bash
unifi dns create nvr.home.arpa --type A_RECORD --value 192.168.40.50 --ttl 300
unifi dns create photos.home.arpa --type CNAME_RECORD --value nas.home.arpa
unifi dns create corp.example.net --type FORWARD_DOMAIN --value 10.0.0.53
```

`--value` is the address, the target domain or the DNS server, depending on the record type.
Record types are `A_RECORD`, `AAAA_RECORD`, `CNAME_RECORD`, `MX_RECORD`, `TXT_RECORD`, `SRV_RECORD` and `FORWARD_DOMAIN`.
Dynamic DNS is a separate subject, `unifi ddns`.

### Traffic

`unifi traffic rules` blocks or allows traffic by app, category, domain, region or address (`--action`, `--matching`).
`unifi traffic routes` sends matching traffic out through a specific interface, usually a VPN client, and has `--kill-switch`.
`unifi traffic lists` holds the reusable port and address lists that firewall policies match on:

```bash
unifi traffic lists create "Web Ports" --type PORTS --set 'items=[{type: PORT_NUMBER, value: 443}]'
unifi traffic rules disable "Kids bedtime"
```

Rules and routes are named by their description.

### Port profiles

A port profile bundles what a switch port should do: which networks it carries (`--forward all|native|customize|disabled`), its PoE mode (`--poe auto|off|pasv24|passthrough`) and isolation.
Assign one to a port with `unifi ports set <device> <port> --profile <name>`.

```console
$ unifi port-profiles get
NAME      FORWARD   POE
All       all       auto
Disabled  disabled  off
IoT       native    auto
Trunk     all       auto
Trusted   native    auto
```

### The rest

`port-forwards`, `routes`, `acls`, `radius`, `ddns` and `vouchers` follow the same pattern with their own typed flags; `unifi <subject> create --help` lists them.

```bash
unifi port-forwards create Minecraft --protocol tcp_udp --port 25565 --to 192.168.40.30 --to-port 25565
unifi routes create "Lab behind Proxmox" --destination 10.99.0.0/24 --next-hop 192.168.40.11
unifi vouchers create Plumber --minutes 120 --guests 1
```

## The settings subject

`unifi settings` is different from the others.
The controller keeps site settings as one object per key, each with its own fields, and they always exist: there is no `create` or `delete`, only `get`, `describe`, `set` and `edit`.

```console
$ unifi settings get
KEY                     FIELDS  DESCRIPTION
auto_speedtest               2  Scheduled internet speed tests
connectivity                 3  Uplink connectivity monitor
country                      1  Regulatory country of the site
dpi                          2  Traffic identification and device fingerprinting
global_ap                    6  Access point defaults: channel widths, transmit power
guest_access                14  Guest hotspot and captive portal
ips                          9  CyberSecure: intrusion detection and prevention
locale                       1  Time zone of the site
magic_site_to_site_vpn       1  Site Magic site-to-site VPN
mgmt                        14  Device management, SSH, auto-updates
ntp                          5  NTP servers handed to devices
radius                       6  Built-in RADIUS server
rsyslogd                     5  Remote syslog and netconsole
shadow_mode                  6  High availability (shadow mode)
snmp                         3  SNMP monitoring
super_mgmt                  15  Controller management and backups
teleport                     2  Teleport one-click VPN
usg                         11  Gateway services: mDNS, UPnP, Geo-IP filtering, offloading
```

The keys your controller has depend on its model and Network version.
Work with a key the way you'd work with any object:

```console
$ unifi settings set mgmt --set led_enabled=false --dry-run
● Would update the setting "mgmt" (dry run):
  ~ led_enabled: true → false
```

All settings come from the internal API.
Field names such as `x_ssh_enabled` are the controller's own and can change between Network versions; `unifi settings describe <key>` always shows what your controller has today.

### Shortcuts

Four areas that people look for by name have shortcuts with typed flags, so you don't need to know which key and field hold a value.
Each has `get` and `set`, and `set` takes `--dry-run`.

#### Automatic updates

```console
$ unifi settings updates get
Automatic updates

Device auto-update      yes
Device update hour      3
Controller auto-update  no
Controller update hour  3
Release channel         release
$ unifi settings updates set --hour 4 --dry-run
● Would update automatic updates (dry run):
  ~ mgmt.auto_upgrade_hour: 3 → 4
```

Flags: `--devices`, `--hour`, `--controller`, `--controller-hour`, `--channel`.
The values live in the keys `mgmt` and `super_mgmt`.

#### CyberSecure

`unifi settings cybersecure` (aliases `ips`, `ids`) covers intrusion detection and prevention, ad blocking, DNS filtering and the honeypot:

```bash
unifi settings cybersecure get --output wide     # also shows where each value lives
unifi settings cybersecure set --mode ips --ad-blocking=true
```

Flags: `--mode disabled|ids|ips`, `--categories`, `--ad-blocking`, `--dns-filtering`, `--honeypot`, `--memory-optimized`.
The list of protected networks is a list of internal network IDs; change it with `unifi settings edit ips`.

#### High availability

`unifi settings ha` (aliases `high-availability`, `shadow-mode`) pairs two gateways so that the second takes over when the first fails.

```bash
unifi settings ha get
unifi settings ha set --enabled=true --failover-delay 15 --dry-run
```

Flags: `--enabled`, `--role`, `--peer`, `--sync-interval`, `--failover-delay`, `--vrrp-id`.

#### Device management

`unifi settings management` (alias `mgmt`) covers status LEDs, alerts, SSH access to devices and a few optional features:

```bash
unifi settings management set --led=false --ssh=true
```

The device SSH password has no flag on purpose.
Set it with `unifi settings edit mgmt`.

## Change many things at once

For more than a handful of changes, or for changes you want reviewed, export the configuration to files and use `unifi diff` and `unifi apply`.
That workflow is the subject of [Configuration as code](apply.md).
