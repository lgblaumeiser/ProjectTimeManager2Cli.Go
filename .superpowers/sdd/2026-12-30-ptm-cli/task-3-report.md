# Task 3 Report — Configuration and credential storage

## Status

Completed and committed.

## Commit

- `5b03b6a feat: add config and secure credentials`

## Implementation

- Added `internal/config/config.go`.
- Exported `config.Config`, `config.Default`, `config.Load(path string) (Config, error)`, and `Config.Override` for explicit flag overlays.
- Added built-in defaults:
  - API URL: `http://localhost:8080`
  - issuer: `http://localhost:1411`
  - client ID: `ptm-cli`
  - format: `table`
  - project name: `ptm`
- Added minimal YAML scalar parsing for API URL, issuer, client ID, format, backend image, Compose file, and project name.
- Added environment precedence for `PTM_API_URL`, `PTM_ISSUER`, `PTM_CLIENT_ID`, `PTM_FORMAT`, `PTM_BACKEND_IMAGE`, `PTM_COMPOSE_FILE`, and `PTM_PROJECT`.
- `Load("")` resolves `~/.ptm/config.yaml`; `~/...` paths are expanded.
- Added `internal/auth/credentials.go` with exported `Credentials`, `SaveCredentials`, `LoadCredentials`, and `DeleteCredentials`.
- Credentials use JSON with issuer, client ID, access/refresh tokens, refresh expiry metadata, and scopes.
- Credential writes use a same-directory temporary file, atomic rename, and Unix modes `0600` for the file and `0700` for the directory.
- Credential paths and generic validation/storage errors do not include token values.

## Tests

- Added `internal/config/config_test.go` for defaults, environment-over-file precedence, file values, and invalid formats.
- Added `internal/auth/credentials_test.go` for save/load, replacement, logout deletion, Unix permissions, and token-safe errors.
- TDD red verification: focused packages initially failed because `Load`, `Credentials`, and credential functions were absent.
- TDD green verification: focused config/auth tests passed.
- Post-implementation verification:
  - `go test ./...` passed.
  - `go vet ./...` passed.
- Working tree was clean after the implementation commit.

## Concerns

- The specification leaves the concrete backend image identifier unresolved. The implementation intentionally leaves `BackendImage` empty unless supplied by configuration or `PTM_BACKEND_IMAGE`; it does not invent a registry or image name.
- The flag precedence API is provided by `Config.Override` because `config.Load(path)` has no flag arguments in the required interface; CLI parsing will apply explicit flags over `Load` results in later tasks.

## Follow-up fix: override validation and token-safe test output

### Root cause

- `Config.Override` previously returned only `Config` and did not validate the final configuration after applying explicit flags.
- The implementation therefore could preserve or introduce unsupported formats and other invalid required values through the CLI-override path.
- One credential replacement test printed a `Credentials` struct with `%+v` on failure.

### Fix

- Changed `Config.Override` to return `(Config, error)`.
- Explicit non-empty override values are applied first; the final merged configuration is then checked by `validate`.
- Unsupported formats now fail with `unsupported output format`.
- Added final required-value validation for API URL, issuer, client ID, and project name.
- Added/updated tests for explicit override precedence and unsupported final formats.
- Removed credential struct formatting and struct-typed failure output from test assertions.

### Verification evidence

- Red: `go test ./internal/config ./internal/auth` initially failed to compile because `Config.Override` returned one value while tests required `(Config, error)`.
- Green: `go test ./internal/config ./internal/auth` passed after the implementation.
- Full suite: `go test ./...` passed with 0 failures.
- Static analysis: `go vet ./...` exited successfully with no findings.
- Formatting: `gofmt -w internal/config/config.go internal/config/config_test.go internal/auth/credentials_test.go` completed.

## Follow-up fix: complete credential test output sanitization

### Root cause

- Several assertions in `internal/auth/credentials_test.go` still passed `err` or other dynamic values to `t.Fatal`, `t.Fatalf`, or `t.Errorf`.
- The token-safety test itself formatted unexpected `err` values and could expose token-bearing details if an implementation regressed.

### Fix

- Replaced dynamic credential-test failures with fixed diagnostic strings.
- Replaced both token-safety `t.Fatalf` calls that formatted `err` with fixed `t.Fatal` messages.
- Replaced remaining `t.Fatal(err)` calls in the credential test file with fixed operation-specific messages.
- Kept assertions that report only non-secret fields such as permissions and scope counts.

### Verification evidence

- `gofmt -w internal/auth/credentials_test.go` completed.
- `go test ./...` passed with 0 failures.
- `go vet ./...` exited successfully with no findings.
- The credential test file now contains no `t.Fatalf` or `t.Errorf` call that prints an error or token-bearing struct/value.
