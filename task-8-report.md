# Task 8: Docker and complete local backend lifecycle

## Implemented

- Added Docker/Compose abstraction with fake-commander support for start, stop, status, logs, pull and follow-log operations.
- Added lifecycle readiness polling and timeout behavior.
- Added `backend start`, `backend stop`, `backend status`, and `backend logs -f|--follow` CLI handlers.
- Added a complete PTM, Pocket ID and JWKS proxy Compose stack.
- Persistent PTM and Pocket ID data are stored below `~/.ptm/backend-data` and `~/.ptm/pocket-id-data`.
- Lifecycle stop uses Compose `stop` only; it never removes containers, volumes or data.
- Docker lifecycle errors are sanitized and do not include environment variables or credentials.
- Added deterministic project names and `--compose-file`/`--image` overrides.

## Verification

- Red phase: focused lifecycle/CLI tests failed because lifecycle and backend packages were absent.
- Green phase: `go test ./internal/docker ./internal/cli` passes.
- Full phase: `go test ./...` passes.
- Static analysis: `go vet ./...` passes.

## Files

- `internal/docker/lifecycle.go`
- `internal/docker/lifecycle_test.go`
- `internal/docker/command.go`
- `internal/cli/backend.go`
- `internal/cli/backend_test.go`
- `compose.yaml`
