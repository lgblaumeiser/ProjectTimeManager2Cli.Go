#!/usr/bin/env bash
set -euo pipefail

if [[ -z "${PTM_BACKEND_DIR:-}" || ! -f "${PTM_BACKEND_DIR}/go.mod" || ! -d "${PTM_BACKEND_DIR}/internal/backup" ]]; then
  echo "PTM_BACKEND_DIR must point to a ProjectTimeManager2.Go checkout" >&2
  exit 1
fi

backend_dir=$(cd "$PTM_BACKEND_DIR" && pwd -P)
cli_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)
umask 077
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/backend"
tar -C "$backend_dir" --exclude=.git -cf - . | tar -C "$work/backend" -xf -
if [[ -L "$work/backend/internal" || -L "$work/backend/internal/backup" || \
      -L "$work/backend/internal/backup/legacy_converter_integration_test.go" || \
      ! -d "$work/backend/internal/backup" ]]; then
  echo "backend backup test path must not contain symbolic links" >&2
  exit 1
fi
cp "$cli_dir/internal/legacybackup/testdata/backend_restore_test.go.txt" "$work/backend/internal/backup/legacy_converter_integration_test.go"

cd "$cli_dir"
go run ./cmd/ptm-convert internal/legacybackup/testdata/legacy-single-user.zip "$work/converted.zip"
cd "$work/backend"
PTM_CONVERTED_BACKUP="$work/converted.zip" go test ./internal/backup -run '^TestConvertedLegacyRestore$' -count=1 -v