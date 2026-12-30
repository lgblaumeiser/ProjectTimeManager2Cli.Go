# SPDX-FileCopyrightText: 2026 Project Time Manager contributors

# SPDX-License-Identifier: MIT

# Project Time Manager CLI

`ptm` is a Go command-line client for the Project Time Manager API. It provides legacy command names and abbreviations, Pocket ID authentication, table and JSON output, backup and restore operations, and Docker lifecycle management for the complete local backend stack.

## Build

```text
go build -o ptm ./
```

Run `./ptm --help` for command help.

## Legacy backups

Build the separate offline converter and convert a legacy single-user backup:

```text
go build -o ptm-convert ./cmd/ptm-convert
./ptm-convert old-backup.zip new-backup.zip
ptm restore new-backup.zip
```

The converter requires UTF-8, truncates seconds and fractional seconds, and does
not migrate accounts or credentials. It leaves the input unchanged and never
overwrites an existing output. Errors are reported on stderr. A restore replaces
the signed-in user's existing activities and bookings. See the
[CLI reference](docs/CLI.md#legacy-backup-conversion) for details.

## Quick start

```text
ptm backend start --image IMAGE[:TAG]
ptm login
ptm la
ptm lb --day -1
ptm ha --month -1
ptm backend status
ptm backend logs
ptm backend stop
```

Protected API commands require a valid local login. Credentials stay in `~/.ptm/credentials.json` with restricted Unix permissions.

Relative dates use separate option and value arguments:

```text
ptm lb --day -1
ptm ha --month -1
ptm pa --period-start -30 --period-end -1
```

Use `--format=json` for machine-readable stdout. `--format table` is the default.

## Documentation

- [CLI reference](docs/CLI.md)
- [Pocket ID authentication](docs/Authentication.md)
- [Docker stack and lifecycle](docs/Docker.md)
- [CI and GitHub Releases](docs/Release.md)

## Tests

```text
go test ./...
go vet ./...
```

## Exit codes

- `0`: success
- `1`: operational or server failure
- `2`: usage or validation error
- `3`: authentication required or refresh failure
- `4`: Docker/backend lifecycle failure