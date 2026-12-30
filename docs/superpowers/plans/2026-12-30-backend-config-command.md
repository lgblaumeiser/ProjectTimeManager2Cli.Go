# Backend Config Command Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add `ptm backend configure` to interactively create a backend-ready `config.yaml` without changing the static Compose file.

**Architecture:** Route the new subcommand through the existing CLI backend dispatcher and pass it a testable input reader. Collect the required image and a project name with its built-in default, validate before writing, and create the selected config path exclusively with restrictive permissions.

**Tech Stack:** Go standard library; existing `internal/config` model and parser; Go tests.

**Spec:** `docs/superpowers/specs/2026-12-30-backend-config-command-design.md`

## Global Constraints

- Keep `compose.yaml` static and unchanged.
- Ask for the backend image; default the project name to `ptm`; leave other settings at built-in defaults.
- Default destination is `~/.ptm/config.yaml`; global `--config PATH` selects a different destination for this command.
- Never overwrite an existing destination; create parent directories with mode `0700` and the config file with mode `0600`.
- Expand a `~/` prefix in `--config PATH` the same way `config.Load` does.
- Accept a backend image only when nonempty and free of whitespace, quotes, backslashes, or control characters; validate project names against `[a-z0-9][a-z0-9_-]*`.
- Invalid interactive values return `ExitUsage`; file and directory errors return `ExitOperational`.
- Use the existing Go CLI and config model; add no dependencies.

## Review Focus

- Empty or ended image input must fail without creating a config; test `TestBackendConfigureRequiresImageAndLeavesNoFile`.
- Empty project-name input must use `ptm`, and generated YAML must load through `config.Load`; test `TestBackendConfigureWritesConfigWithDefaults`.
- Invalid project names must fail before file creation; test `TestBackendConfigureRejectsInvalidProjectName`.
- An image containing whitespace or YAML-escaping characters must fail before file creation; test `TestBackendConfigureRejectsUnsafeImageValue`.
- An existing destination must remain byte-for-byte unchanged; test `TestBackendConfigureDoesNotOverwriteExistingFile`.
- A custom `--config` destination must be honored and written with mode `0600`; test `TestBackendConfigureUsesCustomConfigPathAndRestrictiveMode`.

---

### Task 1: Implement Interactive Backend Configuration

**Files:**
- Modify: `internal/cli/app.go`
- Modify: `internal/cli/backend.go`
- Test: `internal/cli/backend_test.go`
- Test: `internal/cli/help_test.go`
- Modify: `docs/CLI.md`
- Modify: `docs/Docker.md`
- Test: `internal/cli/docs_test.go`

**Interfaces:**
- `App` gains a private `stdin io.Reader`, initialized to `os.Stdin`; package tests can replace it with a `strings.Reader`.
- `runBackendCommand` receives the input reader and dispatches `backend configure` before loading the existing config for lifecycle commands.
- The configure flow writes only `backend_image` and `project_name`; remaining settings continue to come from `config.Default` when loaded.

- [ ] **Step 1: Add failing command tests**

Add tests named in Review Focus. Also verify the default destination under a temporary `HOME`, that `~/` paths expand under that home, that help documents `backend configure`, and that the flow does not create a Compose file or start the backend.

- [ ] **Step 2: Run focused tests and verify failure**

Run: `go test ./internal/cli -run 'TestBackendConfigure|TestRunFormatsGlobalHelp'`
Expected: FAIL because `backend configure` and its injectable prompt input are not implemented.

- [ ] **Step 3: Implement the configure flow**

In `internal/cli/app.go`, initialize and pass `App.stdin`. In `internal/cli/backend.go`, prompt for the required Docker image reference and project name (default `ptm`), reject invalid input before writing, create parent directories with `0700`, and create the destination with exclusive creation and mode `0600`. Serialize only `backend_image` and `project_name` as YAML, clean up a newly created partial file on write failure, and report the resulting path. Do not start Docker or modify `compose.yaml`.

- [ ] **Step 4: Document and test the command**

Document `ptm backend configure`, its required image input, default project name, output path, and non-overwrite behavior in `docs/CLI.md` and `docs/Docker.md`. Add `backend configure` to the required strings in `TestDocumentationCoversLegacyCommandsAndOperations`.

- [ ] **Step 5: Run focused and full verification**

Run: `go test ./internal/cli ./internal/config`
Expected: PASS.

Run: `go test ./...`
Expected: PASS; existing commands and static Compose behavior remain unchanged.