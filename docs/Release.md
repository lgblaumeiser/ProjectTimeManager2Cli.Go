# SPDX-FileCopyrightText: 2026 Project Time Manager contributors

# SPDX-License-Identifier: MIT

# CI and releases

## Push CI

Push and pull-request CI is responsible for the complete build gate:

1. Check out the repository and use a supported Go toolchain.
2. Run formatting checks.
3. Run `go vet ./...`.
4. Run `go test ./...`.
5. Build Linux amd64 and Linux arm64 binaries.
6. Build macOS arm64 where a native or supported runner is available.

CI is expected to use maintained, pinned GitHub Actions. A release must not publish artifacts that failed tests or vet.

## Release workflow

Releases are created only through a manually dispatched GitHub Actions workflow.

Required input:

```text
version/tag: vX.Y.Z
```

Optional inputs may include a backend image or registry URI. The workflow validates the tag as a release version, reruns tests and builds, creates or updates the Git tag, creates or updates the GitHub Release, and uploads binaries and checksums.

Release artifact names use:

```text
ptm-cli-<version>-linux-amd64.tar.gz
ptm-cli-<version>-linux-arm64.tar.gz
ptm-cli-<version>-darwin-arm64.tar.gz
```

Each archive has a matching `.sha256` checksum file. The Release description includes commit subjects and short hashes since the previous matching release tag.

## Release checklist

1. Confirm the branch has passing tests and no uncommitted work.
2. Run the local verification commands:

```text
go test ./...
go vet ./...
GOOS=linux GOARCH=amd64 go build ./...
GOOS=linux GOARCH=arm64 go build ./...
GOOS=darwin GOARCH=arm64 go build ./...
```

3. Dispatch the release workflow with a semantic `vX.Y.Z` tag.
4. Verify the GitHub Release contains all three platform archives and their checksum files.
5. Verify the binary reports the expected version through `ptm --version`.
6. Download one archive and smoke-test `ptm --help` on the matching platform.

No private registry credentials, GitHub tokens, OIDC client secrets or access tokens belong in source files, logs or the Release description.
