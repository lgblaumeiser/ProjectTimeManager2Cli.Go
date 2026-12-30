# SPDX-FileCopyrightText: 2026 Project Time Manager contributors

# SPDX-License-Identifier: MIT

# Docker local backend

The CLI can start and stop the complete local stack: the PTM API backend, Pocket ID identity provider, and JWKS proxy. Docker and Docker Compose must be available.

## Start and inspect

```text
ptm backend start --image IMAGE[:TAG]
ptm backend status
ptm backend logs
ptm backend logs --follow
ptm backend logs -f
```

`--compose-file PATH` overrides the bundled Compose file. `--image` overrides `backend.image`; `PTM_BACKEND_IMAGE`, `PTM_COMPOSE_FILE`, and `PTM_PROJECT` are also supported environment overrides.

A backend image must be configured explicitly. The lifecycle prepares `~/.ptm`, creates bind-mounted data directories, and waits for the API readiness endpoint before reporting success. Docker lifecycle failures include a safe prerequisite or next action without printing credentials or environment values.

## Stop

```text
ptm backend stop
```

`backend stop` runs Compose `stop`. It does not remove containers, volumes, identity data, or the PTM database.

## Persistent data

Persistent state remains below `~/.ptm`:

- `~/.ptm/backend-data/`: PTM SQLite database data
- `~/.ptm/pocket-id-data/`: Pocket ID application data
- `~/.ptm/pocket-id-cache/`: Pocket ID cache data
- `~/.ptm/credentials.json`: local OIDC credentials
- `~/.ptm/config.yaml`: local CLI configuration
- `~/.ptm/backend.log`: optional copied log snapshot

The stack exposes loopback-only ports for local use:

- PTM API: `http://127.0.0.1:8080`
- Pocket ID: `http://127.0.0.1:1411`
- OIDC callback: `http://127.0.0.1:37623/callback`

## Stack services

The bundled `compose.yaml` defines:

- `ptm`: the PTM API image and SQLite bind-mounted database
- `pocket-id`: the Pocket ID identity provider
- `jwks-proxy`: nginx proxy for JWKS verification

Pocket ID and JWKS secrets are generated or supplied below `~/.ptm` through Docker Compose secrets. Do not place real private keys or credentials in documentation or source control.

## Manual checklist

1. Confirm Docker is running.
2. Configure `backend.image` in `~/.ptm/config.yaml` or pass `--image`.
3. Run `ptm backend start --image IMAGE[:TAG]`.
4. Run `ptm backend status` and confirm both the container state and API readiness.
5. Open Pocket ID and complete passkey setup and CLI client provisioning.
6. Run `ptm login` and complete the browser passkey login.
7. Run `ptm la` or `ptm lb --day -1` to confirm protected API access.
8. Run `ptm backend logs` and optionally `ptm backend logs --follow`.
9. Run `ptm backend stop` and verify `ptm backend status` is stopped.
10. Restart with `ptm backend start`; verify persistent PTM and identity data remain available.
