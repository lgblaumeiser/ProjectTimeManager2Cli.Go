# SPDX-FileCopyrightText: 2026 Project Time Manager contributors

# SPDX-License-Identifier: MIT

# Authentication

`ptm` uses Pocket ID with OAuth 2.0 authorization code flow and PKCE. The CLI opens the system browser and does not accept a password or passkey response on the command line.

## Local configuration

The default configuration is:

```yaml
api_url: http://localhost:8080
issuer: http://localhost:1411
client_id: ptm-cli
redirect_uri: http://127.0.0.1:37623/callback
callback_port: 37623
scopes:
  - openid
  - offline_access
  - ptm:access
```

Store overrides in `~/.ptm/config.yaml`, or set the environment variables `PTM_API_URL`, `PTM_ISSUER`, `PTM_CLIENT_ID`, `PTM_AUTHORIZATION_ENDPOINT`, `PTM_TOKEN_ENDPOINT`, `PTM_REDIRECT_URI`, `PTM_CALLBACK_PORT`, `PTM_AUDIENCE`, and `PTM_JWKS_URL`. Precedence is command-line flags, environment variables, `~/.ptm/config.yaml`, then built-in defaults.

The fixed loopback redirect URI is part of the Pocket ID client registration. Provisioning must use `http://127.0.0.1:37623/callback`; do not change the port dynamically. The loopback callback is reachable only on localhost.

## Provision Pocket ID

For a local deployment:

1. Start Pocket ID and the complete stack with `ptm backend start`.
2. Open the Pocket ID deployment interface and register a public OIDC client for the CLI.
3. Set the client ID to `ptm-cli`, or set `client_id` to the registered client ID.
4. Register `http://127.0.0.1:37623/callback` as an allowed redirect URI.
5. Enable authorization code, PKCE S256, and refresh tokens if supported.
6. Configure the `ptm:access` scope and the API audience expected by the backend.
7. Set the issuer and, when discovery is unavailable, the authorization and token endpoints in `~/.ptm/config.yaml`.

Do not commit a client secret for this public CLI. A secret may not be needed or supported by Pocket ID for the loopback authorization-code client.

## Login and logout

```text
ptm login
ptm login status
ptm status
ptm logout
```

`ptm login` starts the authorization flow, validates OAuth state and redirect, and opens the browser for Pocket ID passkey login. `ptm login status` and `ptm status` report credential status without printing token values. `ptm logout` removes local credentials.

An access token is refreshed before API use when it is close to expiry. A refresh expiry or refresh failure requires `ptm login` again. Expired or missing authorization never permits a silent mutation.

## Credential storage

Credentials are stored only in `~/.ptm/credentials.json` as JSON. On Unix, `~/.ptm` is created with `0700` permissions and the credential file with `0600`. Writes replace the file atomically. Access tokens, refresh tokens, passkey material and authorization responses must not appear in terminal output or logs.

Protected commands require valid local credentials. If credentials are missing or unusable, the CLI returns authentication guidance and exit code `3`.
