# Task 4 Report

## RED

Before the fix, the focused refresh/discovery regression test failed:

```text
go test ./internal/auth -run 'TestRefreshExplicitTokenEndpointWithoutAuthorizationEndpoint|TestDiscoveryRejectsIssuerMismatch'
--- FAIL: TestRefreshExplicitTokenEndpointWithoutAuthorizationEndpoint
    login_test.go:116: Refresh() failed: OIDC discovery returned status 500
FAIL
```

This demonstrated that Refresh incorrectly performed discovery despite an explicit `TokenEndpoint` and an empty `AuthorizationEndpoint`.

The issuer mismatch discovery test passed against the existing issuer validation behavior.

## GREEN

After the implementation split discovery behavior between Login and Refresh:

```text
go test ./internal/auth -run 'TestRefreshExplicitTokenEndpointWithoutAuthorizationEndpoint|TestDiscoveryRejectsIssuerMismatch'
ok github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/auth
```

Final verification:

```text
gofmt -w .
go test ./...
ok github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/auth
ok github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/cli
ok github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/config
ok github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/timeperiod

go vet ./...
# exit status 0
```

## Result

- Login discovery requires and resolves both authorization and token endpoints.
- Refresh uses an explicit `TokenEndpoint` without issuer discovery GETs when configured.
- Refresh discovery still validates the discovery document issuer and requires a token endpoint.
- The redundant login-status condition was simplified.
- Legacy Task 4 CLI compatibility tests pass without weakening login-status token-output checks.

## Scope and JWKS hardening follow-up

### RED

Focused regressions were added for:

- refresh responses that omit `offline_access` while retaining `openid` and `ptm:access`;
- refresh responses missing configured `openid` or `ptm:access`;
- OIDC discovery resolution of `jwks_uri`;
- rejection of an absent ID token before claim validation.

The first JWKS/discovery test run failed to compile because discovery did not yet expose `jwks_uri`, and the missing-token test exposed the need for mandatory token presence.

### GREEN

Implemented:

- refresh validation ignores only `offline_access`, while still requiring configured `openid`, `ptm:access`, and other configured access scopes;
- discovery resolves `jwks_uri` and Login refuses login when no JWKS is available;
- Login requires an ID token and verifies its RS256 signature with the resolved JWKS RSA key, issuer, audience, expiration, and not-before claims;
- `JWKSURL` can be loaded from config/environment/flags and is preserved by config overrides.

## Verification

The final verification commands are run after this report update:

```text
gofmt -w .
go test ./...
go vet ./...
```

## JWT claims and login scope fix — 2026-12-30

### Changed

- Changed `Exp`, `Nbf`, and `Iat` JWT claims in `internal/auth/login.go` to `int64` values.
- Added `Exp > 0` validation in both unsigned and JWKS-signed ID-token paths.
- Updated expiration, not-before, and issued-at comparisons to use integer claim values.
- Updated token-response scope validation to require `openid` and `ptm:access` whenever a non-empty scope is returned.
- Added a zero-`exp` regression test.

### Verification

- `gofmt -w internal/auth/login.go internal/auth/login_test.go` completed.
- `go test ./internal/auth` passes.
- `go vet ./...` passes.
- `go test ./...` remains red in `internal/cli`; those tests receive `login required` and exit code 3 instead of their expected argument/help exit codes.

## Expired refresh credential fix — 2026-12-30

### Changed

- Protected credential resolution now rejects credentials immediately when `RefreshExpiry` is nonzero and elapsed, even if the access token is otherwise usable.
- Added a CLI regression test for a future access expiry plus past refresh expiry; it requires exit code 3, login guidance, empty stdout, and no credential disclosure.

### RED

The focused regression test initially failed:

```text
exit code = 0, want 3
```

### GREEN

After the minimal credential-gate change:

```text
ok github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/cli
```

### Final verification

- `gofmt -w $(git ls-files '*.go')` completed.
- `go test ./...` passed for all packages.
- `go vet ./...` completed with no findings.

## DELETE 204 JSON output fix — 2026-12-30

### Changed

- Activity deletion in JSON format now writes `null` to stdout for a 204 response instead of `{"success":true}`.
- Booking deletion in JSON format now writes `null` to stdout for a 204 response instead of `{"success":true}`.
- Table output remains `deleted` on stdout; no success text was added to stderr.
- Updated activity and booking delete regression tests to expect `null`.

### RED

The focused activity 204 test failed before the implementation change:

```text
delete JSON = "{\"success\":true}\n", want null
```

### GREEN

After changing both delete paths:

```text
go test ./internal/cli -run 'Test.*Delete204'
ok github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/cli
```

### Final verification

- `gofmt -w .` completed.
- `go test ./...` passed for all packages.
- `go vet ./...` completed with no findings.
