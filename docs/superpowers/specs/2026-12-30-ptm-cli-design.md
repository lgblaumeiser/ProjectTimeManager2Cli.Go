# Project Time Manager CLI Design

## Status

Approved approach. This document describes the CLI for `ProjectTimeManager2Cli.Go` and requires approval as the written design before implementation planning.

## Intent and why

Provide a Go command-line client for the complete Project Time Manager API in `ProjectTimeManager2.Api/ptm-api.yaml`. The CLI is intended for direct terminal use, scripting, and local operation of the Go backend. It replaces the old Java CLI's API and user-management behavior while preserving familiar command names and abbreviations where they still make sense.

## Goals

- Expose all operations of the PTM OpenAPI specification.
- Preserve the legacy command names and abbreviations for activities, bookings, analyses, backup, restore and licenses.
- Replace obsolete user-manager commands with OIDC login and logout.
- Authenticate with Pocket ID using authorization code with PKCE in a browser.
- Obtain and refresh access and refresh tokens and use the access token for API requests.
- Start, stop, inspect and follow a local backend container image.
- Keep local configuration and credentials in `~/.ptm`.
- Render successful API results as readable tables and errors as understandable stderr text.
- Offer JSON output for automation while keeping tables as the default.
- Build and test the application in GitHub Actions and publish tagged GitHub Releases.

## Non-goals

- Implementing or replacing the PTM backend or its database.
- Supporting the obsolete ProjectTimeManager2.UserManager API.
- Implementing legacy password registration, reset or account-management commands.
- Serving as a graphical application or interactive terminal dashboard.
- Implementing a legacy backup-format converter.
- Building the backend from a sibling checkout as the default release mechanism.

## Anti-goals

- The CLI must not silently accept another user's resources or ignore authorization failures.
- The CLI must not print access tokens, refresh tokens, passkey material or authorization responses in normal or debug output.
- The CLI must not require a backend start only for API commands whose backend is already available remotely.
- The CLI must not store plaintext credentials outside `~/.ptm` or with broader permissions than `0600` on Unix.

## Constraints

- Implementation language: Go.
- Target repository: `ProjectTimeManager2Cli.Go`.
- API authority: `ProjectTimeManager2.Api/ptm-api.yaml`, including all status codes and shared response semantics.
- Authentication authority: the current backend design, which uses Pocket ID and bearer JWT access tokens.
- The CLI has a portable HTTP/OIDC implementation and no mandatory framework for API or token handling.
- Local backend execution uses Docker.
- The default backend image is resolved first locally and then through a configurable container registry.
- The concrete default image identifier remains configuration until a registry owner and published image name are confirmed.
- Local data lives under `~/.ptm`.
- Release binaries target Linux amd64, Linux arm64 and macOS arm64.
- GitHub Actions are stored in `.github/workflows/` and use pinned maintained actions.
- SPDX headers are retained on new source and script files as required by the repository conventions.

## Approaches considered

1. **Generated OpenAPI/OIDC client only**: strongest contract type coverage, but generated code would increase the number of moving parts and make terse legacy command adaptation and custom formatting harder.
2. **Handwritten API and OIDC clients**: small and controllable, but duplicates request and response behavior that could drift from OpenAPI.
3. **Hybrid handwritten HTTP/OIDC core with legacy command facade** — chosen. It keeps dependencies minimal, gives explicit status-code handling, makes table and JSON rendering independent of transport, and allows legacy aliases without coupling API resource names to command names.

For Docker lifecycle management, direct Docker CLI invocation is chosen over embedding an orchestration library. Docker Compose is also acceptable when the selected backend distribution exposes a Compose file. The implementation must not require either mechanism to be hidden behind an opaque service abstraction.

## Command model

The CLI keeps the legacy command-first model. Long commands and aliases from the reference client are retained for operations that still exist:

- `add_activity` (`aa`)
- `change_activity` (`ca`)
- `list_activities` (`la`)
- `add_booking` (`ab`)
- `delete_booking` (`db`)
- `change_booking` (`cb`)
- `add_break` (`br`)
- `list_bookings` (`lb`)
- `hour_analysis` (`ha`)
- `activities_analysis` (`ac`)
- `projects_analysis` (`pa`)
- `backup`
- `restore`
- `licenses`

Global flags include `-h`/`--help`, `--api-url`, `--format=table|json`, and `--config`. Long and short command aliases invoke the same implementation. Obsolete user-manager commands are not implemented: `register_user`, `set_user`, `change_password`, `reset_password`, `delete_user`, and `show_user` are replaced by `login` and `logout` plus credential status.

New commands:

- `login`: discover or use configured OIDC endpoints, open a browser, start a loopback callback, perform authorization code plus PKCE, and store tokens.
- `logout`: delete the current local credentials and, if supported, revoke or otherwise invalidate the browser session as a best-effort step.
- `backend start`: start or reuse the configured backend container and wait for readiness.
- `backend stop`: stop managed backend containers.
- `backend status`: show readiness and container state without exposing secrets.
- `backend logs`: print or follow backend container logs.
- `completion`: generate shell completion if a standard command framework supports it.

Legacy commands are the primary interface. Resource-first and verb-first aliases may be added later only if they do not change legacy behavior.

## API coverage

The CLI exposes these API operations directly:

- activities: list, create, patch and delete;
- bookings: list by day/range, create, patch, delete and add break;
- analyses: `hours`, `activities` and `projects` for a start and optional exclusive end date;
- backup: download a ZIP archive;
- restore: upload a ZIP archive;
- licenses: download plain-text attribution information.

The CLI includes the activity ID, booking ID, date, time, activity and comment fields from the OpenAPI models. It validates required values locally and returns server validation and status meanings without discarding response text. Mutating operations show a concise success result or a meaningful error.

## Authentication and credentials

`login` uses an Authorization Code flow with PKCE against the configured Pocket ID issuer and client ID. The CLI creates a high-entropy verifier and S256 challenge, starts a loopback HTTP listener, opens the authorization URL, and validates state and the redirect. The browser flow supports passkeys through Pocket ID rather than username/password input in the CLI.

The credential file is `~/.ptm/credentials.json`. It stores the issuer, client ID, access token, refresh token, refresh expiry metadata and scopes. On Unix the file is created with `0600` permissions and writes replace it atomically. The directory is created with `0700` permissions. Windows and macOS use the same document structure and platform-appropriate file protections.

Token access is limited to API use. Access tokens are never arguments to backend lifecycle commands and are never written to logs or process listings. Requests include `Authorization: Bearer <access-token>`. Before an API request, the CLI refreshes an expired or close-to-expiry access token. A refresh failure exits with a login-required message and does not silently retry a mutating operation with no credentials.

If a remote backend is configured without local login, `login` remains available and credentials remain usable across CLI invocations. If no token is configured, protected commands return `401`/`403`-style guidance that directs the user to `login`.

## Backend lifecycle and local storage

`~/.ptm` contains:

- `config.yaml` for API URL, issuer, client ID, backend image, backend Compose/project settings and format defaults;
- `credentials.json` for credentials with restricted permissions;
- `backend.log` for a copied or followed snapshot of backend containers when lifecycle logging is stored locally;
- data directories or bind-mounted database volumes for the local backend.

Docker state must be visible and repeatable. The default data location is `~/.ptm/backend-data/`; this directory may be mounted into the backend as a Docker bind mount rather than retained as unnamed Docker state. If Docker is unavailable or the image is missing, the command prints the exact failed prerequisite and safe next action.

The backend image resolution order is:

1. configured exact image;
2. local Docker image with that name/tag;
3. pull from the configured registry.

The first implementation may require an explicit image setting. The config key for the setting is `backend.image`; no Registry image is assumed silently. `backend start` waits for the API readiness endpoint and reports failure if it does not become ready within a configurable timeout.

The backend's logs and volumes must remain under `~/.ptm`. Container runtime state may use a named project/volume only as an implementation detail, but persistent database or data files must be represented in the local `.ptm` directory or copied to it in a deterministic location.

## Output and errors

Tables are the default. JSON is available through `--format=json` and remains valid JSON with no human status text mixed into stdout. Text output goes to stdout and diagnostics go to stderr.

Analyses remain string tables as returned by the API. Overlap error rows and 204 empty responses are displayed rather than converted into fictional tabular success. Backup downloads use `-o`/`--output` with an explicit local filename; stdout is not used for binary ZIP data unless a force flag is provided.

HTTP errors use a stable text format:

- HTTP status and short reason;
- API response text when it is safe and useful;
- command hint for authentication or validation failures;
- no secrets or response headers containing authorization data.

Exit codes: `0` success, `1` operational/server failure, `2` invalid usage or validation, `3` authentication required or refresh failure, `4` backend lifecycle or Docker failure.

## GitHub Actions

The push workflow runs on pushes and pull requests to the repository. It checks out code, sets up the supported Go toolchain, runs formatting and vet checks, runs all unit/integration tests, and builds Linux amd64 and Linux arm64 binaries. macOS arm64 is built and tested where a native runner is available.

The release workflow is manually triggered through `workflow_dispatch`. It requires a version/tag input and optionally an image/backend URI. It validates the tag as a release version, runs tests and builds, creates or updates the Git tag, creates a GitHub Release, uploads binaries and their checksums, and includes commit history in the Release description. The commit list starts after the previous matching release tag and includes short hashes and subjects.

A release cannot publish untested binaries. All build artifacts use the CLI version in `main` or a package-level version value for `ptm --version`.

## Testing

- Unit tests for command parsing, legacy aliases, flags, PKCE, state validation, credential permissions and refresh decisions.
- HTTP transport tests for bearer headers, JSON and binary bodies, status mappings and redirects.
- OIDC tests for authorization URL, callback success/failure, state mismatch and refresh.
- API contract tests with an HTTP test server covering activities, bookings, analyses, break, backup and restore.
- Table and JSON output tests, including overlap error rows and 204 no-content responses.
- Backend lifecycle tests using a fake Docker/Compose interface for start, stop, status, readiness and logs.
- Integration tests in CI with the repository test suite and cross-platform builds.
- Manual test plan for passkey login and Docker backend startup.

## Security

- OIDC state and PKCE protect browser login.
- Loopback callbacks listen only on localhost.
- Credential files are not committed or logged.
- API and OIDC HTTP timeouts are bounded.
- TLS certificate failures are not bypassed automatically.
- Refresh tokens are retained only in local credential storage and rotated when returned.
- Authorization is verified by the backend; the CLI does not infer permissions locally.
- Backend lifecycle output excludes environment variables and secrets.

## Open decisions

- Exact published image identifier and release registry owner.
- Whether the first implementation shells out to Docker Compose or Docker CLI for backend lifecycle.
- Whether `login` also performs OIDC discovery or requires explicit issuer, authorization and token endpoints in `config.yaml`.
- Exact legacy command option names and positional parameters for each operation; these will be derived from the reference CLI but adapted only where API fields changed.
- Whether macOS Keychain integration is included in a later iteration; it is non-goal for the first release, where `credentials.json` with restricted permissions is authoritative.

## Acceptance

The implementation is accepted when:

- All CLI operations defined by this specification are documented and reachable through a command.
- The OpenAPI `GET /activities/{activityId}` and `GET /bookings/{bookingId}` operations are intentionally not exposed as CLI commands.
- Legacy names and abbreviations invoke exactly the corresponding API implementation.
- Browser login obtains and refreshes an access token and stores no secret in logs.
- Logout removes local credentials.
- Default output is readable and `--format=json` is valid machine output.
- Backend start/stop/status/logs work with a configured Docker image.
- Persistent backend data remains under `~/.ptm`.
- Push CI builds and tests all required targets.
- Manual release workflow creates a tag and GitHub Release with binaries and commit list.

## Product decisions resolved by review

- `backend start` starts the complete local stack: the PTM backend, Pocket ID and the JWKS proxy required for local authentication. A remote API configuration remains an alternative and suppresses no-op Docker lifecycle commands should not require a local stack.
- `backend stop` stops managed containers and leaves containers and persistent data available for a subsequent start. It never removes data or identity volumes.
- `restore` requires interactive confirmation before replacing existing data. Non-interactive automation must pass `--force` explicitly.
- Exact image names and Pocket ID provisioning values remain configuration until the deployment artifacts provide confirmed values.

## Command interface additions

Direct API coverage does not add separate get commands for individual activity or booking IDs. The existing activity and booking list, mutation and delete commands cover the required CLI operations; individual resource reads remain an HTTP API capability but are not exposed as CLI commands.

`login status` is a read-only command that reports whether credentials exist, whether the access token is currently usable, and whether a refresh token is configured, without printing token values.

`backend logs` supports `-f`/`--follow`; without it, it prints a bounded recent snapshot. Configuration precedence is command-line flags, environment variables, `~/.ptm/config.yaml`, then built-in defaults.

The loopback callback uses a fixed configured localhost port. It is not chosen dynamically because Pocket ID clients require a pre-registered redirect URI.

Docker lifecycle commands accept a `--compose-file` override. The default stack is provided with the CLI or located in a documented, stable location below `~/.ptm`. Container and project names are derived deterministically and do not expose credentials.

JSON output represents mutated resources as the same JSON object returned by the API. A 204 operation produces `null` on stdout and an optional success line on stderr. Tables remain the default. Backup requires `-o`/`--output`; restore requires a local ZIP path and `--force` in non-interactive mode.

Release artifact names use `ptm-cli-<version>-<goos>-<goarch>.tar.gz` for Linux and macOS. Checksums use the same base name with a `.sha256` suffix.

## Relative days and months

Date and period command-line options accept either an absolute ISO value or a relative integer:

- `-d`/`--day` accepts `YYYY-MM-DD` or a negative integer representing days relative to the local current date. For example, `--day -1` selects yesterday and `--day -7` selects seven days ago.
- `-m`/`--month` accepts `YYYY-MM` or a negative integer representing months relative to the local current month. It is available only for analysis commands. For example, `--month -1` selects the previous calendar month.
- `-s`/`--period-start` accepts `YYYY-MM-DD` or a negative integer representing a day relative to the local current date.
- `-e`/`--period-end` accepts `YYYY-MM-DD` or a negative integer representing a day relative to the local current date. It remains an exclusive API end date.

Option and value are separate arguments; `--day -1` is valid, while `--day=-1` is not supported.

When `--month` is used, the CLI resolves the first day of the selected month as `startdate` and the first day of the following month as exclusive `enddate`. The CLI sends only absolute `YYYY-MM-DD` values to the API. A date selection is resolved once for a command invocation and must not change while the command is running.

Relative day options resolve `--day -1`, `--period-start -1` and `--period-end -1` consistently against the same command-local current date. Relative month options resolve `--month -1` to the first day of the previous month and the exclusive first day of the current month. Zero, positive integers and `--option=value` syntax are rejected with exit code `2` and a usage hint.

Negative integers are strictly negative. Positive integers and zero are invalid for relative date and month options. Absolute date strings must be valid calendar dates. Absolute month strings must be valid `YYYY-MM` month values.

For analyses, mutually exclusive shortcuts such as `--month`, `--day` and `--week` must not be combined. `--period-start` may be combined with `--period-end`; if `--period-end` is omitted, the existing API/legacy default behavior applies. `--period-start` and `--period-end` must not be combined with `--month`, `--day` or `--week`.

Examples:

```text
lb --day -1
ha --month -1
ha --period-start -7 --period-end -1
ac --day 2026-12-29
pa --period-start -30
```
