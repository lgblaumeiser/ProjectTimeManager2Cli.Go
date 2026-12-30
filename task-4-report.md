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
