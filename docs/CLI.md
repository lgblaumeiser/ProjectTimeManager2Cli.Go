# SPDX-FileCopyrightText: 2026 Project Time Manager contributors

# SPDX-License-Identifier: MIT

# CLI reference

The executable is named `ptm`. Global options may be placed before or among command arguments:

```text
ptm [--api-url URL] [--config PATH] [--format table|json] <command> [options]
ptm -h | --help
```

Global options:

- `-h`, `--help`: show command help.
- `--api-url URL`: override the API base URL.
- `--config PATH`: load a different `~/.ptm/config.yaml`-compatible configuration file.
- `--format table|json`: select output. The default is `table`; `json` writes valid JSON only to stdout.

## Activity commands

| Long command | Abbreviation | Purpose |
|---|---|---|
| `add_activity` | `aa` | Create an activity. |
| `change_activity` | `ca` | Change an activity. |
| `delete_activity` | `da` | Delete an activity. |
| `list_activities` | `la` | List activities. |

Examples:

```text
ptm aa --project-name "Project One" --activity-name "Review" --project-id P1 --activity-id T1
ptm ca 7 --activity-name "Release review" --hidden false
ptm da 7
ptm la
ptm la --hidden true
```

Activity fields use `--project-name`, `--activity-name`, `--project-id`, `--activity-id`, and `--hidden true|false`.

## Booking commands

| Long command | Abbreviation | Purpose |
|---|---|---|
| `add_booking` | `ab` | Add a booking. |
| `delete_booking` | `db` | Delete a booking. |
| `change_booking` | `cb` | Change a booking. |
| `add_break` | `br` | Add a break. |
| `list_bookings` | `lb` | List bookings for a day or range. |

Examples:

```text
ptm ab --day 2026-12-30 --start 09:00 --end 12:00 --activity 7 --comment "Implementation"
ptm cb 9 --end 17:30 --comment "Updated"
ptm db 9
ptm br --day 2026-12-30 --start 12:00 --length 30
ptm lb --day -1
ptm lb --day 2026-12-29
ptm lb --period-start -30 --period-end -1
```

The booking day and break day accept `YYYY-MM-DD` or a relative day integer. Times use `HH:mm`; `24:00` is accepted as an exclusive end time where supported.

## Analysis commands

| Long command | Abbreviation | Purpose |
|---|---|---|
| `hour_analysis` | `ha` | Run hour analysis. |
| `activities_analysis` | `ac` | Run activity analysis. |
| `projects_analysis` | `pa` | Run project analysis. |

Choose exactly one period form:

```text
ptm ha --month -1
ptm ac --day -1
ptm pa --period-start -30 --period-end -1
ptm ha --day 2026-12-29
```

`--month`, `--day`, and `--week` are mutually exclusive. `--period-start` and `--period-end` cannot be combined with those shortcuts. Analysis period ends are exclusive dates and are sent to the API as absolute `YYYY-MM-DD` values.

## Date syntax

Relative day and period values are negative integers, and the option and value are separate arguments:

```text
--day -1
--period-start -30
--period-end -1
```

Do not use equals syntax such as `--day=-1`.

Aliases:

- `-d`, `--day`
- `-m`, `--month`
- `-s`, `--period-start`
- `-e`, `--period-end`
- `-w`, `--week` (absolute weeks are not supported as negative relative values)

- `--day -1`: yesterday.
- `--month -1`: the previous calendar month, from its first day up to but excluding the first day of the current month.
- `--period-start -30`: 30 days before the command-local current date.
- `--period-end -1`: yesterday as an exclusive end date.

Absolute values use `YYYY-MM-DD` for days and `YYYY-MM` for months. Zero and positive integers are rejected. One command invocation uses one local current-date snapshot.

## Authentication

```text
ptm login
ptm login status
ptm logout
ptm status
```

`login` uses Pocket ID in a browser. `login status` and `status` report credential usability without printing tokens. Protected commands require valid local credentials; run `ptm login` after a login-required response.

## Backup and restore

Backup downloads require an explicit output file:

```text
ptm backup --output backup.zip
ptm backup -o backup.zip
```

Restore requires a local ZIP path. Interactive use is confirmed before the archive is applied; automation must use `--force`:

```text
ptm restore backup.zip
ptm restore backup.zip --force
```

An invalid archive or API validation failure must not remove existing resources. Keep the archive secret and validate it before transfer when it contains project data.

## Legacy backup conversion

Build and run the standalone converter without a login or network connection:

```text
go build -o ptm-convert ./cmd/ptm-convert
./ptm-convert old-backup.zip new-backup.zip
ptm restore new-backup.zip
```

The input ZIP may contain data for at most one user and must use UTF-8. User
records are checked but accounts and credentials are not migrated. Seconds and
fractional seconds are truncated, not rounded. Input ZIP and uncompressed JSON
are each limited to 16 MiB. The input is left unchanged; an existing output,
including a symbolic or hard link, is never overwritten. On Linux and macOS,
the output and temporary file have permissions `0600`; a private temporary
directory has permissions `0700`. Publication uses open directory handles and
an atomic hard link, and requires filesystem support for these operations.
Other platforms reject conversion rather than use an unsafe fallback.

These protections assume that the filesystem enforces Unix permissions and
hard-link semantics. They do not protect against privileged processes or other
processes running as the same user. A user who can modify the output directory
may rename directories, remove or replace the published output, or prevent
cleanup; avoid shared writable output directories for sensitive backups.
Directory identity is checked before and after publication, but pathnames can
still change between checks or afterward. Network and unusual filesystems may
provide weaker guarantees. Publication is not a durability guarantee after a
crash or power loss.

Success reports activity and booking counts and the output path. Errors go to
stderr and include the affected archive entry when possible. A cleanup error
is reported with the temporary directory path; temporary data may remain. An
error after publication explicitly reports that the output was published in
the originally opened directory and does not delete it. Exit codes are `0` for
success, `1` for conversion or operating errors, and `2` for incorrect usage.
Run `ptm-convert --help` for usage.

**Restore replaces the signed-in user's existing activities and bookings.**
Back up current data first; the old username need not match the signed-in user.

## Licenses

```text
ptm licenses
ptm licenses --format json
```

## Local backend

The Docker lifecycle commands manage the complete PTM, Pocket ID and JWKS stack:

```text
ptm backend configure
ptm backend start
ptm backend status
ptm backend logs
ptm backend logs --follow
ptm backend logs -f
ptm backend stop
```

`backend configure` interactively writes a config file (default `~/.ptm/config.yaml`) and does not start Docker. It requires a backend image input, defaults the project name to `ptm` when left blank, and refuses to overwrite an existing destination. Use global `--config PATH` to write to another file.

`backend stop` stops containers but never deletes persistent data. Persistent state remains below `~/.ptm`; see [Docker.md](Docker.md).

## Exit codes

- `0`: success
- `1`: operational or server failure
- `2`: usage or validation error
- `3`: authentication required or refresh failure
- `4`: Docker/backend lifecycle failure

## Unsupported legacy resource reads

The legacy activity and booking list/mutation commands cover the CLI resource operations. Individual activity and booking lookups are intentionally not exposed by this CLI.
