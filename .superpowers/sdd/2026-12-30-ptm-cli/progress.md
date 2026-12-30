# SDD ledger — plan: /tmp/ptm-cli-implementation/docs/superpowers/plans/2026-12-30-ptm-cli.md

## Setup

- Repository: `/tmp/ptm-cli-implementation`
- Branch: `feature/ptm-cli-implementation`
- Base: `27b26ccd369507a1956328284f1defa461d6de2b522888d05ce39eec593524d7`
- Baseline: `go test ./...` fails because Task 1 creates `go.mod` and no Go module exists yet.
- Ruling: baseline failure is expected from the plan, not a defect; proceed to Task 1.

## Pre-flight conflict scan

| Tasks / interfaces | Findings and ruling |
|---|---|
| Task 1 foundation / all later tasks | No existing Go module exists; Task 1 is the explicit owner of scaffolding. Ruling: proceed. |
| Task 2 timeperiod / Task 1 parser | Task 2 modifies `internal/cli/app.go` after Task 1 creates it. Ruling: interfaces must remain `App.Run` and exit code 2. |
| Task 3 config/auth / Task 4 auth | Credential types are introduced by Task 3 and consumed by Task 4. Ruling: Task 3 must create stable exported credentials and credential-store functions named in the plan. |
| Task 4 auth / Task 5 API | Task 4 refreshes tokens; Task 5 consumes token provider. Ruling: pass a token-provider interface through `api.NewClient`, adapt it to credentials later. |
| Task 5 API / Tasks 6-7 | API methods and DTO types are produced by Task 5 and consumed by command handlers. Ruling: keep OpenAPI field names and 204/HTTPError distinctions. |
| Task 6 legacy CLI / Task 7 infrastructure | Shared table/JSON output and App state are consumed by both. Ruling: no get activity or get booking commands. |
| Task 8 Docker / Task 4 auth | Local stack must expose configured Pocket ID and JWKS endpoints. Ruling: exact public values remain configuration; implementation remains isolated behind interfaces. |
| Task 9 docs / Tasks 1-8 | Docs describe commands and date syntax after implementation. Ruling: no get activity or get booking documentation. |
| Task 10 workflows / Task 11 verification | Workflows consume builds and tests produced by prior tasks. Ruling: no publishing until tests pass. |

## Tasks

- [x] Task 1: Go project and CLI foundation
- [x] Task 2: Relative date and month resolution
- [x] Task 3: Configuration and credential storage
- [x] Task 4: OIDC authorization code with PKCE
- [x] Task 5: HTTP API client and typed response handling
- [x] Task 6: Activities, bookings and legacy command handlers
- [x] Task 7: Analysis, backup, restore and licenses commands
- [x] Task 8: Docker and complete local backend lifecycle
- [x] Task 9: Documentation and manual acceptance
- [x] Task 10: GitHub Actions push and release workflows
- [ ] Task 11: Final branch verification

## Task 2 reviewer fix

- [x] Task 2: Relative date and month resolution — reviewer fix complete.
- Added March 31, 2026 regression coverage for relative month resolution.
- Relative month now anchors at the first day of the injected `now` month before applying negative months.
- Negative week values are rejected for `--week` and `-w`; relative integers remain limited to day/month/period options.
- Verification: focused packages passed, `go test ./...` passed, `go vet ./...` passed.

## Task 5 ruling
- [x] Full restore field/date/reference validation is owned by Task 7, not Task 5. Task 5 only validates archive structure and direct activity references.

## Optional booking endtime/comment fix — 2026-12-30

- Root cause: `ValidateBackupJSON` incorrectly included `comment` in the booking required-fields check.
- Fix: booking required fields are now `id`, `bookingday`, `starttime`, and `activity`; `endtime` and `comment` remain optional.
- Regression coverage: a booking containing only the four required fields is accepted.
- Verification:
  - `go test ./internal/api -run TestBackupJSONFullRestoreValidation` — passed.
  - `go test ./internal/api ./internal/cli` — passed.
  - `go vet ./internal/api ./internal/cli` — passed.

## Task 8 completion

- [x] Task 8: Docker and complete local backend lifecycle
- Added Docker/Compose lifecycle, complete stack Compose template, backend CLI commands, fake-commander coverage and no-secret error handling.
- Verification: `go test ./...` passed; `go vet ./...` passed.

## Stop Decision
- Task 10 stopped by user before completion. The Agent dispatch reported a length-limit error. No subagent process remained active. Partial uncommitted files exist under .github/ and scripts/ and will not be committed or completed in this run.
