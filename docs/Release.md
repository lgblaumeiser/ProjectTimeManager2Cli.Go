# SPDX-FileCopyrightText: 2026 Project Time Manager contributors

# SPDX-License-Identifier: MIT

# CI and releases

## Push CI

Push and pull-request CI is responsible for the complete build gate:

1. Check out the repository and use a supported Go toolchain.
2. Run formatting checks.
3. Run `go vet ./...`.
4. Run `go test ./...`.
5. Run the workflow checker and Python script tests.
6. Convert the synthetic legacy fixture and test its actual restore in an isolated copy of the backend.
7. Build both `ptm` and `ptm-convert` for Linux amd64, Linux arm64 and macOS arm64.

CI is expected to use maintained, pinned GitHub Actions. A release must not publish artifacts that failed tests or vet.
CI and the release test gate use backend commit `d71887d7d9867f8b3fc5722201237196e93fc1e0` from
`lgblaumeiser/ProjectTimeManager2.Go`. When updating this pin, verify that the commit is published and
update both workflows together. The integration script copies the supplied backend, including any
local changes, so a local run against a modified checkout does not prove that the pinned commit passed.

## Release workflow

Releases are created only through a manually dispatched GitHub Actions workflow.

Required input:

```text
version/tag: vX.Y.Z
```

Optional inputs may include a backend image or registry URI. The workflow validates the tag as a release version, reruns tests and builds, and checks all downloaded archives and checksums before creating and pushing the Git tag and creating the GitHub Release. An existing tag is rejected.

Release artifact names use:

```text
ptm-cli-<version>-linux-amd64.tar.gz
ptm-cli-<version>-linux-arm64.tar.gz
ptm-cli-<version>-darwin-arm64.tar.gz
```

Each archive contains exactly the executable regular files `ptm` and `ptm-convert`, checked as ELF or Mach-O binaries for the target architecture. The archive verifier uses `go version -m` to check the exact main package path embedded in each binary, without executing it; Go must therefore be available when running the verifier. These build metadata identify the programs but are not an authenticity guarantee. The Release publishes one `SHA256SUMS` file with a checksum for each archive; the per-archive `.sha256` files are intermediate workflow artifacts. The Release description includes commit subjects and short hashes since the previous matching release tag.

## Release checklist

1. Confirm the branch has passing tests and no uncommitted work.
2. With Go 1.27, Python 3 and PyYAML installed, and a backend checkout at the path shown below, run the local verification commands:

```text
go test ./...
go vet ./...
test -z "$(gofmt -l .)"
python3 scripts/check-workflows.py
python3 -m unittest discover -s scripts -p 'test_*.py'
PTM_BACKEND_DIR=../ProjectTimeManager2.Go scripts/test-legacy-backend-restore.sh
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./...
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build ./...
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build ./...
(
	umask 077
	build_dir=$(mktemp -d)
	trap 'rm -rf "$build_dir"' EXIT
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o "$build_dir/ptm-convert-linux-amd64" ./cmd/ptm-convert
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o "$build_dir/ptm-convert-linux-arm64" ./cmd/ptm-convert
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -o "$build_dir/ptm-convert-darwin-arm64" ./cmd/ptm-convert
)
```

3. Dispatch the release workflow with a semantic `vX.Y.Z` tag.
4. Verify the GitHub Release contains all three platform archives and `SHA256SUMS`, with one checksum for each archive.
5. Verify the binary reports the expected version through `ptm --version`.
6. Download one archive and smoke-test `ptm --help` and `ptm-convert --help` on the matching platform.

No private registry credentials, GitHub tokens, OIDC client secrets or access tokens belong in source files, logs or the Release description.
