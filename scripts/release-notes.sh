#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Project Time Manager contributors
# SPDX-License-Identifier: MIT

set -euo pipefail

if [[ $# -lt 1 || -z "$1" ]]; then
  echo "usage: $0 <tag> [backend-image]" >&2
  exit 1
fi

tag="$1"
backend_image="${2:-}"

if [[ ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$ ]]; then
  echo "Invalid release tag: $tag" >&2
  exit 1
fi

previous_tag="$(git tag --merged HEAD --sort=-v:refname | grep -v -Fx "$tag" | head -n 1 || true)"

cat <<EOF
## $tag

EOF

if [[ -n "$backend_image" ]]; then
  printf 'Backend image: `%s`\n\n' "$backend_image"
fi

if [[ -n "$previous_tag" ]]; then
  echo "## Commits since $previous_tag"
  echo
  if git rev-parse --verify --quiet "refs/tags/$tag" >/dev/null; then
    git log --no-merges --pretty=format:'- %h %s' "$previous_tag..$tag"
  else
    git log --no-merges --pretty=format:'- %h %s' "$previous_tag..HEAD"
  fi
else
  echo "## Commits"
  echo
  git log --no-merges --pretty=format:'- %h %s' "$tag"
fi

echo
echo
echo "## Checksums"
echo
echo 'SHA-256 checksums are published as `SHA256SUMS` in this release.'
