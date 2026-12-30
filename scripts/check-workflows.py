#!/usr/bin/env python3

import re
import subprocess
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[1]
WORKFLOWS = ROOT / ".github" / "workflows"
SCRIPTS = ROOT / "scripts"


def fail(message: str) -> None:
    print(f"FAIL: {message}", file=sys.stderr)
    raise SystemExit(1)


def workflow_on(data: object) -> dict:
    if not isinstance(data, dict):
        return {}
    value = data.get("on", data.get(True, {}))
    return value if isinstance(value, dict) else {}


for name in ("ci.yml", "release.yml"):
    path = WORKFLOWS / name
    if not path.is_file():
        fail(f"missing workflow: {path.relative_to(ROOT)}")
    try:
        path.read_text(encoding="utf-8")
    except OSError as exc:
        fail(f"cannot read {path.relative_to(ROOT)}: {exc}")

ci_text = (WORKFLOWS / "ci.yml").read_text(encoding="utf-8")
release_text = (WORKFLOWS / "release.yml").read_text(encoding="utf-8")

ci = yaml.safe_load(ci_text)
release = yaml.safe_load(release_text)
for name, data, text in (("ci.yml", ci, ci_text), ("release.yml", release, release_text)):
    try:
        data = yaml.safe_load(text)
    except yaml.YAMLError as exc:
        fail(f"invalid YAML in {name}: {exc}")
    if not isinstance(data, dict) or "jobs" not in data:
        fail(f"{name} must contain a jobs mapping")

for text, name in ((ci_text, "ci.yml"), (release_text, "release.yml")):
    for action in re.findall(r"uses:\s*([^\s#]+)", text):
        if action.startswith("./"):
            continue
        if not re.search(r"@[0-9a-f]{40}$", action):
            fail(f"unpinned action in {name}: {action}")

for shell_script in sorted(SCRIPTS.glob("*.sh")):
    result = subprocess.run(
        ["bash", "-n", str(shell_script)],
        check=False,
        capture_output=True,
        text=True,
    )
    if result.returncode != 0:
        fail(f"bash syntax check failed for {shell_script.relative_to(ROOT)}: {result.stderr.strip()}")

ci_triggers = workflow_on(ci)
if "push" not in ci_triggers:
    fail("ci.yml must run on push")
if "pull_request" not in ci_triggers:
    fail("ci.yml must run on pull_request")

for required in (
    "gofmt -l .",
    "go test ./...",
    "go vet ./...",
    "linux/amd64",
    "linux/arm64",
    "darwin/arm64",
):
    if required not in ci_text:
        fail(f"ci.yml missing required check/build target: {required}")

release_triggers = workflow_on(release)
dispatch = release_triggers.get("workflow_dispatch")
if not isinstance(dispatch, dict) or "inputs" not in dispatch:
    fail("release.yml must be manually dispatchable")
inputs = dispatch["inputs"]
for input_name in ("tag", "backend-image"):
    if input_name not in inputs:
        fail(f"release.yml workflow_dispatch missing {input_name} input")

for required in (
    "linux-amd64",
    "linux-arm64",
    "darwin-arm64",
):
    if required not in release_text:
        fail(f"release.yml missing build matrix target: {required}")

release_jobs = release.get("jobs") if isinstance(release, dict) else {}
release_job = release_jobs.get("release") if isinstance(release_jobs, dict) else None
if not isinstance(release_job, dict):
    fail("release.yml missing release job")

for required in (
    "git tag -a",
    "git push origin",
    "softprops/action-gh-release",
    "scripts/release-notes.sh",
):
    if required not in release_text:
        fail(f"release.yml missing required release feature: {required}")

# Release workflow blocker checks
if "pattern: ptm-cli-*" not in release_text:
    fail("release.yml download-artifact pattern must be ptm-cli-*")
if "pattern: ptm-cli-*-'" in release_text or 'pattern: ptm-cli-*-' in release_text:
    fail("release.yml download-artifact pattern must not end in a hyphen")

strict_bash_tag_fragment = r"^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-(0|[1-9][0-9]*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*)(\.(0|[1-9][0-9]*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*))*)?$"
strict_python_tag_fragment = r"^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-((?:0|[1-9][0-9]*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*)(?:\.(?:0|[1-9][0-9]*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*))*))?$"
for name, text, expected_fragment in (
    ("release.yml", release_text, strict_bash_tag_fragment),
    ("release-notes.sh", (SCRIPTS / "release-notes.sh").read_text(encoding="utf-8"), strict_python_tag_fragment),
):
    if expected_fragment not in text:
        fail(f"{name} missing strict SemVer release-tag regex")

print("workflow syntax checks passed")
