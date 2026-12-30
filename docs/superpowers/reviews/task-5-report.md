# Task 5 Report

## Findings addressed

- Expanded `httptest` contract coverage for activity create/get/patch/delete, booking create/get/patch/delete, break creation, all analysis analyzers and date parameters, and 404 typed responses.
- Added provider-refresh-failure coverage proving mutations do not reach the HTTP server.
- Added bounded backup ZIP validation: payload is limited to 16 MiB, `zip.NewReader` must succeed, `backup.json` must be the only entry, and its decompressed data is bounded.
- Restore now validates the local archive before token-provider refresh or any HTTP upload.
- HTTP error messages are trimmed, bounded to 1024 bytes, reject CR/LF and control characters, reject authorization/cookie/token patterns, and fall back to the generic status text.

## TDD

- Confirmed the review regression tests failed before implementation for unsafe HTTP messages and acceptance of invalid ZIP structures.
- Added contract tests for bearer headers, mutations, 404 responses, analysis parameters, refresh failures, and valid/invalid backup archives.

## Verification

- `gofmt -w .` — passed.
- `go test ./...` — passed.
- `go vet ./...` — passed.

## Commit

- Task 5 review fixes have been recorded on the feature branch.

## API defensive contract completion — 2026-12-30

### Added

- Added a 403 Forbidden HTTP contract test covering status, typed `HTTPError`, and `getActivities` operation context.
- Added credential-pattern HTTP response coverage for `access_token`, refresh tokens, JWT, Bearer, Authorization, Cookie/Set-Cookie, and client secrets, plus NUL/CRLF controls.
- Hardened `sanitizeHTTPErrorMessage` and `SanitizeHTTPError` against bearer, authorization, cookie, token, JWT, and secret patterns and control characters.
- Completed backup ZIP validation for regular `backup.json` entries and v1 JSON shape with array-valued activities and bookings.

### TDD

- The credential-pattern test first failed for refresh-token, JWT, and client-secret response bodies.
- The implementation passed the targeted 403 and credential-pattern tests after broadening sensitive-pattern checks.
- Full-suite backup regressions were also corrected by using valid v1 fixtures and a real symlink mode for the non-regular-entry test.

### Final verification

- `gofmt -w .` — passed.
- `go test ./...` — passed for all packages.
- `go vet ./...` — passed with no findings.

## Final review closure — 2026-12-30

### Added

- Expanded HTTP secret detection to cover `password`, `api_key`, `apikey`, `private_key`, `credentials`, `client_secret`, `access_token`, and `refresh_token`.
- Added direct `SanitizeHTTPError` bounds so message and operation text are limited to 1024 bytes, with UTF-8-safe truncation.
- Replaced backup top-level RawMessage checks with typed validation of `version`, activity elements, and booking elements.
- Rejected missing required activity fields and booking fields, including ID, date/time, and activity references.
- Rejected booking references that do not match an activity ID in the backup; no get operations are used for validation.

### TDD

- Added red tests for all requested secret names, direct HTTPError length, missing activity/booking fields, and unknown booking activity references.
- Confirmed the focused API tests failed before implementation and passed after the typed validator and sanitizer changes.

### Final verification

- `gofmt -w .` — passed.
- `go test ./...` — passed for all packages.
- `go vet ./...` — passed with no findings.
