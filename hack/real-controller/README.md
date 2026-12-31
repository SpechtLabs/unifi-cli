# Real controller for contract checks

The mock controller (`pkg/mockcontroller`) is hand-written from the documented and observed wire formats of UniFi Network.
This directory runs a real, self-hosted UniFi Network Server next to it, so those formats can be compared against the real thing.

It is a development aid, not part of CI: a fresh controller has no API key, and the only way to create one is by hand in its web interface.

## What you get

`docker compose --profile real up -d` starts two containers defined in [`docker-compose.yaml`](../../docker-compose.yaml):

| Service | Image | Purpose |
| --- | --- | --- |
| `real-controller` | `lscr.io/linuxserver/unifi-network-application` | UniFi Network Server on `https://localhost:8444` |
| `real-controller-db` | `mongo` | The database the server needs, initialized by [`init-mongo.sh`](init-mongo.sh) |

The controller has no devices and no clients.
It answers the configuration endpoints (networks, WiFi, firewall, settings) with real shapes, and the device, client and statistics endpoints with empty lists.

## One-time setup

1. Start the stack and wait for the first boot, which takes a few minutes:

   ```bash
   docker compose --profile real up -d
   docker compose logs -f real-controller
   ```

2. Open `https://localhost:8444` and accept the self-signed certificate.
3. Walk through the setup wizard.
   Choose the advanced setup and skip the UI account sign-in to create a local administrator; no cloud account is needed.
4. Create an API key under **Settings → Control Plane → Integrations**.
   The controller shows the key only once.
5. Store the key outside the repository, for example in your shell session:

   ```bash
   read -rs UNIFI_REAL_API_KEY && export UNIFI_REAL_API_KEY
   ```

The setup survives restarts because both containers keep their state in named volumes.

## Comparing against the mock

A self-hosted server serves the Network application at the root of port 8443.
There is no `/proxy/network` prefix; that prefix only exists on UniFi OS consoles, which the mock imitates.

```bash
# Real controller
curl -sk -H "X-API-KEY: ${UNIFI_REAL_API_KEY}" https://localhost:8444/integration/v1/sites

# Mock controller
curl -sk -H 'X-API-KEY: demo-api-key' https://localhost:8443/proxy/network/integration/v1/sites
```

Point `unifi-cli` at `https://localhost:8444` as the controller address and at the stored key, with TLS verification disabled for the self-signed certificate.

Useful endpoints to compare, all read-only:

| API family | Path below the Network root |
| --- | --- |
| Official | `/integration/v1/info`, `/integration/v1/sites`, `/integration/v1/sites/{siteId}/networks` |
| Internal | `/api/s/default/rest/setting`, `/api/s/default/rest/networkconf`, `/api/s/default/stat/health` |
| Internal v2 | `/v2/api/site/default/trafficrules`, `/v2/api/site/default/content-filtering`, `/v2/api/site/default/qos-rules` |

## Limits

- These steps follow the image's and UniFi's documentation and were not replayed end to end when this file was written. Menu names move between releases; treat them as a guide and correct this file when they differ.
- The API key cannot be created without the browser, so this stack cannot run unattended.
- Whether the internal API (`/api/...`, `/v2/api/...`) accepts an API key depends on the UniFi Network version. Check with `curl` before assuming a difference is a bug in the mock.
- Without adopted hardware, nothing here verifies the device, port, client, event or statistics formats. Those come from a physical console.
- The image tag in `docker-compose.yaml` is pinned. Bump it together with `ApplicationVersion` in `pkg/mockcontroller/options.go` when you re-check the mock against a newer release.
- The database passwords default to throwaway values for local use. Override them with `UNIFI_REAL_MONGO_ROOT_PASSWORD` and `UNIFI_REAL_MONGO_PASSWORD` if the ports are reachable by anyone else.

## Teardown

```bash
docker compose --profile real down            # keep the setup
docker compose --profile real down --volumes  # forget everything
```
