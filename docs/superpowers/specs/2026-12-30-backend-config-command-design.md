# Backend Config Command Design

## Intent

Provide an interactive way to create `~/.ptm/config.yaml` for the local backend, so users do not need to edit YAML by hand. The command creates configuration only; `ptm backend start` remains a separate action.

## Goals and Non-Goals

- Ask for the required backend image and explain that it is a Docker image reference supplied by the user's deployment.
- Ask for the Compose project name with the existing `ptm` default; leave other CLI settings to built-in defaults.
- Keep `compose.yaml` static and unchanged; do not generate or customize its contents.
- Do not configure OIDC or remote API settings in this focused setup command.

## Approaches

- **Backend setup (selected):** collect the image and project name, then write the CLI's config file. This stays focused on enabling the local backend and preserves existing defaults.
- **Full CLI setup:** additionally ask for API, OIDC, output and callback settings. This collects more than backend startup needs and makes a routine setup unnecessarily long.

## Behavior

- Add `ptm backend configure`; the default output is `~/.ptm/config.yaml`, and the existing global `--config PATH` selects another output path for this command.
- The image prompt is required; the project name prompt accepts Enter for `ptm`.
- Create the parent directory with restrictive permissions and write the file with mode `0600`.
- Refuse to overwrite an existing destination so existing configuration is not silently lost; the user can choose another path with `--config`.
- Validate collected values before writing; on invalid or incomplete input, report the issue and leave no partial config file.

## Constraints and Calls

- Reuse the current Go CLI and config model; no new dependencies.
- This is a small change. The implementer may choose exact prompt wording and test seams, while preserving the behaviors above.