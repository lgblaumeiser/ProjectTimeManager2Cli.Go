<!--
SPDX-FileCopyrightText: 2026 Project Time Manager contributors
SPDX-License-Identifier: MIT
-->

# Task 6 Implementation Report

## Scope

Implemented the activity and booking legacy command handlers and output formatters:

- Activity aliases: `aa`, `ca`, `la`, `add_activity`, `change_activity`, `list_activities`
- Booking aliases: `ab`, `db`, `cb`, `br`, `lb`, `add_booking`, `delete_booking`, `change_booking`, `add_break`, `list_bookings`
- Table and JSON renderers in `internal/output`
- API client wiring and credential protection in `internal/cli/app.go`
- Relative `lb --day` resolution and 204 delete handling

## Test Evidence

Executed successfully:

```text
gofmt -w internal/cli internal/output
go test ./...
go vet ./...
```

`go test ./...` passed for all packages:

- root package: no test files
- `internal/api`
- `internal/auth`
- `internal/cli`
- `internal/config`
- `internal/output`
- `internal/timeperiod`

`go vet ./...` completed with no diagnostics.

Task 6 tests cover activity and booking aliases, add/change/list/delete/break operations, table/JSON output helpers, credentials, relative booking-day resolution, and 204 handling.

## Repository State

Before commit, the implementation is in the pending files under `internal/cli`, `internal/output`, and the Task 6 app registration changes in `internal/cli/app.go`.

## Review Fixes

Replaced the placeholder activity 204 test, which previously invoked `ca`, with real DELETE coverage:

- Registered `da` and `delete_activity` activity commands.
- Added HTTP assertions for `DELETE /activities/7` and `DELETE /bookings/9`.
- Verified 204 responses produce `{"success":true}` in JSON mode and `deleted` in table mode.
- Tightened `lb --day -1` coverage to require the request query value to be the resolved absolute yesterday date, not the raw `-1` argument.
- Added booking delete alias coverage for both `db` and `delete_booking`.

### Fresh Verification

```text
gofmt -w .
go test ./...
go vet ./...
git diff --check
```

All commands completed successfully; `go test ./...` passed for every package and `go vet ./...` reported no diagnostics.
