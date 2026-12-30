# Task 2: Relative date and month resolution

## Status

Complete.

## Implementation

- Added `internal/timeperiod/timeperiod.go` with exported `MonthRange`, `Range`, `ResolveDay`, `ResolveMonth`, and `ResolvePeriod` interfaces.
- Added `internal/timeperiod/dateparser.go` for strict negative integer parsing and exact ISO `YYYY-MM-DD` / `YYYY-MM` parsing.
- Relative days resolve to midnight in the injected `now` location; relative months resolve `[first day of selected month, first day of following month)`.
- Period resolution keeps the end exclusive and rejects an end before the start.
- Updated `internal/cli/app.go` to accept separate `--day -1`, `--month -1`, `--period-start -30`, and `--period-end -1` syntax.
- Added equals-syntax rejection and mutually exclusive/conflicting shortcut checks for day, month, week, period-start, and period-end.

## TDD evidence

Red:
- Ran `go test ./internal/timeperiod` before implementation.
- The package failed to build because `ResolveDay`, `ResolveMonth`, and `ResolvePeriod` were undefined.

Green:
- Ran `go test ./internal/timeperiod`; passed.
- Ran `go test ./...`; passed with no failures.
- Ran `go vet ./...`; passed with no diagnostics.
- Post-commit rerun: `go test ./...` passed; `go vet ./...` passed.

## Tests added

- Relative and absolute day resolution.
- Leap-year day and year-boundary resolution.
- Invalid day values: zero, positive, malformed, and invalid calendar dates.
- Relative and absolute month resolution.
- Leap-year month and year-boundary month ranges.
- Invalid month values: zero, positive, malformed, and invalid calendar months.
- Relative and absolute periods with exclusive end values and end-before-start rejection.
- Parser acceptance for separate option/value syntax.
- Parser rejection of equals syntax and conflicting shortcut combinations.

## Commit

- Commit: `0e9d95e feat: add relative day and month periods`
- Branch: `feature/ptm-cli-implementation`
- Working tree: clean after post-commit verification.

## Concerns

- None observed in Task 2 scope.

## Reviewer Fix Report

### Important: March 31 month normalization

Root cause: `ResolveMonth("-N", now)` applied `AddDate(0, n, 0)` directly to `now`. For March 31 and relative month values, Go's `AddDate` can normalize to the end of the wrong or current month depending on the target month. The fix constructs the first day of `now`'s current month first, then applies `-N` months; the selected month is then normalized only from an already-safe day 1.

Regression test:
- `TestResolveMonthRelativeFromMarch31` uses `2026-03-31 18:30 UTC` and `ResolveMonth("-1", now)`.
- Expected `[2026-02-01, 2026-03-01)`, where the end remains the exclusive first day of the current month.

Red evidence: before the fix, the test returned `[2026-03-01, 2026-04-01)`.

### Minor: negative `--week` values

Root cause: the parser's generic negative-value branch accepted any negative integer, including for `--week`/`-w`, although relative integers are specified only for `--day`, `--month`, `--period-start`, and `--period-end`.

Fix: `validDateOptionValue` now canonicalizes the option and rejects negative values specifically for `week` before the generic negative-integer branch.

Regression test:
- `TestRunRejectsNegativeWeekValue` verifies both `lb --week -1` and `lb -w -1` return exit code `2`.

Red evidence: before the fix, both isolated invocations returned exit code `0`.

## Final Fix Verification

- Focused red: `go test ./internal/timeperiod ./internal/cli` failed the March 31 and negative-week regressions.
- Focused green: `go test ./internal/timeperiod ./internal/cli` passed both packages after the fix.
- Full suite: `go test ./...` passed with no failures.
- Vet: `go vet ./...` passed with no diagnostics.
- Final diff review: only the month resolution, week option validation, and their regression tests changed.

## Final Concerns

- None observed in Task 2 scope.
