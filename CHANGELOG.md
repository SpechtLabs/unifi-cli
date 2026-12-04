# Changelog

## [0.2.1](https://github.com/SpechtLabs/unifi-cli/compare/v0.2.0...v0.2.1) (2026-12-04)


### Bug Fixes

* **deps:** update ginkgo to v2.35.0 ([#27](https://github.com/SpechtLabs/unifi-cli/issues/27)) ([e345a52](https://github.com/SpechtLabs/unifi-cli/commit/e345a52372afb8ee26c3863a766c0e408f1f58de))

## [0.2.0](https://github.com/SpechtLabs/unifi-cli/compare/v0.1.1...v0.2.0) (2026-11-30)


### ⚠ BREAKING CHANGES

* **filter:** use filt-rs for --filter instead of our own filter language ([#22](https://github.com/SpechtLabs/unifi-cli/issues/22))

### Features

* **cache:** cache sites, completion data and the dashboard snapshot on disk, with `--no-cache` and `UNIFI_NO_CACHE` ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **devices:** continue past a target that cannot be acted on and report one result per target ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **events:** accept the flags of `get` on the bare subject ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **export:** accept every command name and alias, and avoid file name collisions ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* faster startup, on-disk cache, certificate pinning and reworked output ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **filter:** use filt-rs for --filter instead of our own filter language ([#22](https://github.com/SpechtLabs/unifi-cli/issues/22)) ([a21ad31](https://github.com/SpechtLabs/unifi-cli/commit/a21ad318e58513b506b179f7d4d86fb03491185d))
* **login:** pin a controller's certificate at sign-in and report a changed pin with both fingerprints ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **login:** replace or revoke the Site Manager key created by `--sso` ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **settings:** add `--set-stdin` and `--passphrase-stdin`, and refuse secrets in `--set` values ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **settings:** show human labels for enum values and curated `describe` layouts ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **shell:** stage configuration changes until `commit`, and follow the command line's confirmation rule ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **theme:** add theme create, edit and delete commands and an ASCII mode ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))


### Bug Fixes

* **apply:** reject unknown fields and non-canonical kinds, and refuse references to another site ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **deps:** update go.yaml.in/yaml to v4 ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **errors:** show the controller's own message once, with advice that stands on its own ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **logging:** log each failed request once with method, path and status ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **mock:** listen on loopback by default and refuse demo sign-in elsewhere ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **ports:** handle port ranges beyond the device without a panic ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **security:** redact secrets in shell output, history, logs and exports through one classifier ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))
* **security:** refuse redirects to another origin so the API key never leaves the controller ([728f21d](https://github.com/SpechtLabs/unifi-cli/commit/728f21d419c9690402d5d86d8e57e63de49cc75d))

## [0.1.1](https://github.com/SpechtLabs/unifi-cli/compare/v0.1.0...v0.1.1) (2026-11-30)


### Features

* **logout:** revoke the API key that a UI account sign-in created ([f4d26a3](https://github.com/SpechtLabs/unifi-cli/commit/f4d26a3d264fca9b88b460f2f7046acf38b54a2c))


### Bug Fixes

* **dashboard:** fit short terminals and align the topology keys ([36b12b0](https://github.com/SpechtLabs/unifi-cli/commit/36b12b05e39155024772e87a4b8b4b9f32e66fe0))
* **ports:** say why a port selection is empty ([d706e12](https://github.com/SpechtLabs/unifi-cli/commit/d706e1212796059b749ba63f37e2057fd959bd2f))

## 0.1.0 (2026-11-30)


### Features

* initial release of unifi-cli ([2382a48](https://github.com/SpechtLabs/unifi-cli/commit/2382a4803aeea9fe7311a6aee8fe4ee2598ef97b))
