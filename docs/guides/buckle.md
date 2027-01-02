---
title: Roll out with Buckle
createTime: 2027/01/02 10:00:00
---

[Buckle](https://github.com/SierraSoftworks/buckle) rolls out changes from a Git repository in phases, with plans to approve, health checks and drift detection.
`unifi buckle serve` is a Buckle plugin: it offers the `unifi` driver, which keeps the networks, WiFi networks and switch port profiles of a UniFi site as the repository describes them.
The units hold the same manifests that `unifi export` writes, so a site's configuration moves into Buckle as it is.

## Run the plugin

The plugin connects to the Buckle server, proves who it is, and serves the targets whose `served_by` lets it in.
It reads no context and no stored credentials of unifi-cli: each target brings its controller's address and API key.

A Nomad job can fetch a release and run it with its workload identity:

```hcl
task "unifi" {
  driver = "exec"
  config { command = "local/unifi", args = ["buckle", "serve"] }

  artifact {
    source = "https://github.com/SpechtLabs/unifi-cli/releases/download/v${var.version}/unifi-cli_${var.version}_linux_amd64.tar.gz"
  }

  identity {
    name = "buckle"
    aud  = ["buckle"]
    file = true
    ttl  = "1h"
  }

  env {
    BUCKLE_SERVER        = "https://buckle.home:7700"
    BUCKLE_IDENTITY_FILE = "${NOMAD_SECRETS_DIR}/nomad_buckle.jwt"
    BUCKLE_STATE_DIR     = "${NOMAD_ALLOC_DIR}/data"
  }
}
```

Without a workload identity, start it once with a host's enrolment token in `BUCKLE_TOKEN`; it keeps the token the server gives it in exchange in `BUCKLE_STATE_DIR`.
`unifi buckle serve --help` lists the variables, and the [Buckle plugin documentation](https://github.com/SierraSoftworks/buckle/blob/main/docs/units/plugins.md) covers identities and `served_by`.

## Describe a site as a target

A target is one site of one controller.

```yaml
# buckle.yaml
fleet:
  targets:
    home:
      driver: unifi
      served_by: 'plugin.issuer == "nomad" && plugin.subject == "default/unifi"'
      spec:
        url: https://192.168.1.1
        api_key: "{{ secrets.UNIFI_API_KEY }}"
        site: Default
secrets:
  UNIFI_API_KEY: { env: UNIFI_API_KEY }
```

| Key | Description |
| --- | --- |
| `url` | The controller's address, as `unifi login` takes it. |
| `api_key` | An API key that may change the site. Keep it in a Buckle secret. |
| `site` | The site's name or internal reference. Default: `default`. |
| `insecure_skip_tls_verify` | Accept any certificate of the controller. |
| `ca_file` | A PEM file with the controller's certificate authority, where the plugin runs. |

The plugin keeps one client per target, and builds a new one only when the target's spec changes.

## Describe objects as units

A unit lists its manifests under `resources`: files beside its `unit.yaml`, or manifests of their own.
They are applied in the order of the list and removed in the reverse one.

```yaml
# unifi/lab/unit.yaml
description: The lab's VLAN and its WiFi network.
spec:
  resources:
    - network.yaml                      # as `unifi export networks` writes it
    - kind: WifiBroadcast
      metadata: { name: Lab WiFi }
      spec:
        type: STANDARD
        enabled: true
        network: { type: SPECIFIC, networkId: Lab }
        securityConfiguration:
          type: WPA2_PERSONAL
          passphrase: "{{ secrets.LAB_WIFI_PASSPHRASE }}"
```

- **Kinds**: `Network`, `WifiBroadcast` and `PortProfile`. Leave `metadata.site` out: the target says which site a unit is for.
- **Found by name**: an object is matched on the controller by its `metadata.name`, as `unifi apply` matches it, so the plugin keeps no state. Fields a manifest leaves out keep the controller's values.
- **References by name**: a field that refers to another object, such as `networkId`, `zoneId` or `native_networkconf_id`, may name it instead of holding its ID. An object that an earlier step of the plan makes is looked up when that step is done. Plans show names wherever the controller's objects are known.
- **Across units**: a unit whose objects refer to another unit's lists it in `needs`, such as `needs: [unifi/lab]`. Buckle applies the needed unit first and removes it last.
- **Secrets**: a passphrase from a Buckle secret shows in a plan as the secret's fingerprint. Secrets the controller already holds never show; a changed one shows as `<redacted>` on the old side.

## What a rollout does

- **Plans** create or change each object whose manifest differs from the controller, and show the differing lines.
- **Health** reads whether each object is on the site, and enabled where the unit says `enabled: true`.
- **Drift** is a change on the controller to a field a manifest states. It shows as drift in Buckle, and an approved repair puts the unit's values back.
- **Removal** of a unit deletes its objects, the last one first. Objects the controller defines itself, such as the default network, stay.
- **Dropped objects**: an object that leaves a unit, or whose name changes, is deleted after the unit's other steps, the last one first. A unit can't see the others, so moving an object to another unit deletes it too; a drift repair of the other unit makes it again. The plugin knows a unit as its last successful apply had it: an object that a failed apply created, and that the next commit drops, stays on the controller.

## Try it without a controller

`unifi-mock` serves a demo site, and `buckle plugin test` runs the plugin against a test server that checks what a real one relies on:

```console
$ unifi-mock --listen 127.0.0.1:18443 &
$ cd pkg/buckle/testdata
$ UNIFI_API_KEY=demo-api-key LAB_WIFI_PASSPHRASE=lab-passphrase-1 \
    buckle plugin test -c initial --then changed unifi buckle serve
✓ It registers with a driver that the repository uses
✓ Planning changes nothing: a second plan is the same
✓ It makes units after those that they need
✓ Removed units leave nothing behind
…
The plugin keeps its promises.
```
