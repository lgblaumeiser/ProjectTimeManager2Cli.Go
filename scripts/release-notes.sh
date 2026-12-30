#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Project Time Manager contributors
# SPDX-License-Identifier: MIT

set -euo pipefail

if [[ $# -lt 1 || -z "$1" ]]; then
  echo "usage: $0 <tag> [backend-image]" >&2
  exit 1
fi

TAG_PATTERN='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-(0|[1-9][0-9]*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*)(\.(0|[1-9][0-9]*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*))*)?$'
tag="$1"
backend_image="${2:-}"

if [[ ! "$tag" =~ $TAG_PATTERN ]]; then
  echo "Invalid release tag: $tag" >&2
  exit 1
fi

previous_tag="$(python3 - "$tag" <<'PY'
import functools
import re
import subprocess
import sys

TAG_RE = re.compile(r'^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-((?:0|[1-9][0-9]*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*)(?:\.(?:0|[1-9][0-9]*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*))*))?$')
current = sys.argv[1]


def parse(tag):
    match = TAG_RE.fullmatch(tag)
    if not match:
        return None
    major, minor, patch = int(match.group(1)), int(match.group(2)), int(match.group(3))
    prerelease = match.group(4)[1:] if match.group(4) else None
    return major, minor, patch, prerelease


def compare(a, b):
    for left, right in zip(a[:3], b[:3]):
        if left != right:
            return -1 if left < right else 1
    left_pre = a[3]
    right_pre = b[3]
    if left_pre is None and right_pre is None:
        return 0
    if left_pre is None:
        return 1
    if right_pre is None:
        return -1
    left_ids = left_pre.split('.')
    right_ids = right_pre.split('.')
    for left, right in zip(left_ids, right_ids):
        if left == right:
            continue
        left_numeric = left.isdigit()
        right_numeric = right.isdigit()
        if left_numeric and right_numeric:
            return -1 if int(left) < int(right) else 1
        if left_numeric != right_numeric:
            return -1 if left_numeric else 1
        return -1 if left < right else 1
    if len(left_ids) == len(right_ids):
        return 0
    return -1 if len(left_ids) < len(right_ids) else 1


current_parsed = parse(current)
if current_parsed is None:
    sys.exit(1)

result = subprocess.run(["git", "tag", "--list"], check=True, capture_output=True, text=True)
candidates = []
for tag in result.stdout.splitlines():
    if tag == current:
        continue
    parsed = parse(tag)
    if parsed is not None and compare(parsed, current_parsed) < 0:
        candidates.append((tag, parsed))

candidates.sort(key=functools.cmp_to_key(lambda a, b: compare(b[1], a[1])))
if candidates:
    print(candidates[0][0])
PY
)"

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
  if git rev-parse --verify --quiet "refs/tags/$tag" >/dev/null; then
    git log --no-merges --pretty=format:'- %h %s' "$tag"
  else
    git log --no-merges --pretty=format:'- %h %s' HEAD
  fi
fi

echo
echo
echo "## Checksums"
echo
echo 'SHA-256 checksums are published as `SHA256SUMS` in this release.'
