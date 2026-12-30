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


def steps_for(data: dict, job: str, workflow: str) -> list:
    jobs = data.get("jobs", {})
    selected = jobs.get(job, {}) if isinstance(jobs, dict) else {}
    steps = selected.get("steps", []) if isinstance(selected, dict) else []
    if not isinstance(steps, list) or not steps:
        fail(f"{workflow} missing {job} steps")
    return [step for step in steps if isinstance(step, dict)]


def required_python_checks(data: dict, job: str, workflow: str) -> None:
    steps = steps_for(data, job, workflow)
    for command in ("python3 scripts/check-workflows.py", "python3 -m unittest discover -s scripts -p 'test_*.py'"):
        matches = [step for step in steps if str(step.get("run", "")).strip() == command]
        if len(matches) != 1 or any(key in matches[0] for key in ("if", "continue-on-error")):
            fail(f"{workflow} must run Python checks unconditionally in {job}: {command}")


def required_restore(data: dict, job: str, workflow: str) -> str:
    steps = steps_for(data, job, workflow)
    checkouts = [step for step in steps if isinstance(step.get("with"), dict)
                 and step["with"].get("repository") == "lgblaumeiser/ProjectTimeManager2.Go"]
    if len(checkouts) != 1:
        fail(f"{workflow} must check out the backend once in {job}")
    checkout = checkouts[0]
    settings = checkout["with"]
    ref = settings.get("ref")
    if not isinstance(ref, str) or not re.fullmatch(r"[0-9a-f]{40}", ref):
        fail(f"{workflow} backend checkout must use a full commit ID")
    if not str(checkout.get("uses", "")).startswith("actions/checkout@") or not settings.get("path"):
        fail(f"{workflow} backend checkout must use actions/checkout with a path")
    matches = [step for step in steps if str(step.get("run", "")).strip() == "scripts/test-legacy-backend-restore.sh"]
    if len(matches) != 1:
        fail(f"{workflow} missing required backend restore test in {job}")
    test = matches[0]
    if steps.index(checkout) >= steps.index(test) or any(key in checkout or key in test for key in ("if", "continue-on-error")):
        fail(f"{workflow} backend checkout and restore test must run unconditionally in order")
    env = test.get("env", {})
    if not isinstance(env, dict) or env.get("PTM_BACKEND_DIR") != settings["path"]:
        fail(f"{workflow} restore test must use the backend checkout path")
    return ref


def required_converter_build(data: dict, workflow: str) -> None:
    steps = steps_for(data, "build", workflow)
    for step in steps:
        commands = str(step.get("run", "")).splitlines()
        if any(re.fullmatch(r"\s*go build\s+.*-o\s+ptm-convert\s+\./cmd/ptm-convert\s*", line) for line in commands):
            if "if" in step or "continue-on-error" in step:
                fail(f"{workflow} converter build must not be optional")
            return
    fail(f"{workflow} missing converter build")


def required_macos_runner(data: dict, workflow: str) -> None:
    build = data.get("jobs", {}).get("build", {})
    matrix = build.get("strategy", {}).get("matrix", {}).get("include", [])
    targets = [target for target in matrix if isinstance(target, dict)
               and target.get("goos") == "darwin" and target.get("goarch") == "arm64"]
    if build.get("runs-on") != "${{ matrix.runner }}" or len(targets) != 1 or targets[0].get("runner") != "macos-26":
        fail(f"{workflow} must use the pinned macOS arm64 runner macos-26")


ci_backend_ref = required_restore(ci, "check", "ci.yml")
required_python_checks(ci, "check", "ci.yml")
required_converter_build(ci, "ci.yml")
required_macos_runner(ci, "ci.yml")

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

if required_restore(release, "validate-and-test", "release.yml") != ci_backend_ref:
    fail("CI and release must test the same backend revision")
required_python_checks(release, "validate-and-test", "release.yml")
required_converter_build(release, "release.yml")
required_macos_runner(release, "release.yml")
release_build = steps_for(release, "build", "release.yml")
archive_steps = [step for step in release_build if 'tar -czf "dist/${output}" ptm ptm-convert' in str(step.get("run", ""))]
if len(archive_steps) != 1:
    fail("release.yml archive must contain both ptm and ptm-convert at the published path")
archive = archive_steps[0]
archive_lines = [line.strip() for line in str(archive["run"]).splitlines() if line.strip()]
if archive_lines != [
    "mkdir -p dist",
    'version="${TAG#v}"',
    'output="ptm-cli-${version}-${GOOS}-${GOARCH}.tar.gz"',
    'go build -trimpath -ldflags="-s -w -X main.version=${version}" -o ptm ./',
    "go build -trimpath -o ptm-convert ./cmd/ptm-convert",
    'tar -czf "dist/${output}" ptm ptm-convert',
] or any(key in archive for key in ("if", "continue-on-error")):
    fail("release.yml archive build must produce the published archive unconditionally")
if archive.get("env") != {"GOOS": "${{ matrix.goos }}", "GOARCH": "${{ matrix.goarch }}", "CGO_ENABLED": 0, "TAG": "${{ inputs.tag }}"}:
    fail("release.yml archive build must use the matrix target and release tag")
run_steps = [step for step in release_build if "run" in step]
if len(run_steps) != 2 or run_steps[0] is not archive:
    fail("release.yml archive build must not have additional commands")
checksum = run_steps[1]
checksum_lines = [line.strip() for line in str(checksum["run"]).splitlines() if line.strip()]
if (checksum_lines != [
        'version="${TAG#v}"',
        "cd dist",
        'shasum -a 256 "ptm-cli-${version}-${GOOS}-${GOARCH}.tar.gz" > "ptm-cli-${version}-${GOOS}-${GOARCH}.tar.gz.sha256"',
    ] or checksum.get("env") != {"GOOS": "${{ matrix.goos }}", "GOARCH": "${{ matrix.goarch }}", "TAG": "${{ inputs.tag }}"}
        or any(key in checksum for key in ("if", "continue-on-error"))):
    fail("release.yml archive checksum must match the published archive")
upload_steps = [step for step in release_build if str(step.get("uses", "")).startswith("actions/upload-artifact@")]
if len(upload_steps) != 1:
    fail("release.yml must upload the build artifact")
upload = upload_steps[0]
upload_settings = upload.get("with", {})
if (not isinstance(upload_settings, dict)
        or upload_settings.get("name") != "ptm-cli-${{ matrix.goos }}-${{ matrix.goarch }}"
        or set(str(upload_settings.get("path", "")).split()) != {"dist/*.tar.gz", "dist/*.sha256"}
        or upload_settings.get("if-no-files-found") != "error"
        or release_build.index(checksum) >= release_build.index(upload)
        or any(key in upload for key in ("if", "continue-on-error"))):
    fail("release.yml build artifact must upload the published archives and checksums")
release_steps = steps_for(release, "release", "release.yml")
downloads = [step for step in release_steps if str(step.get("uses", "")).startswith("actions/download-artifact@")]
publications = [step for step in release_steps if str(step.get("uses", "")).startswith("softprops/action-gh-release@")]
if len(downloads) != 1 or len(publications) != 1:
    fail("release.yml must download and publish the release artifacts")
download, publication = downloads[0], publications[0]
download_settings = download.get("with", {})
publication_settings = publication.get("with", {})
if (not isinstance(download_settings, dict) or download_settings.get("pattern") != "ptm-cli-*"
        or download_settings.get("path") != "dist" or download_settings.get("merge-multiple") is not True
        or not isinstance(publication_settings, dict)
        or set(str(publication_settings.get("files", "")).split()) != {"dist/*.tar.gz", "dist/SHA256SUMS"}
        or publication_settings.get("fail_on_unmatched_files") is not True
        or release_steps.index(download) >= release_steps.index(publication)
        or any(key in download or key in publication for key in ("if", "continue-on-error"))):
    fail("release.yml release must publish the downloaded archives and combined checksums")
verifications = [step for step in release_steps if step.get("name") == "Verify release archives"]
if len(verifications) != 1:
    fail("release.yml missing release verification")
verification = verifications[0]
tags = [step for step in release_steps if step.get("name") == "Create and push release tag"]
if len(tags) != 1:
    fail("release.yml missing release tag")
tag = tags[0]
tag_lines = [line.strip() for line in str(tag.get("run", "")).splitlines() if line.strip()]
if (tag_lines != [
        'git config user.name "github-actions[bot]"',
        'git config user.email "41898282+github-actions[bot]@users.noreply.github.com"',
        'if git rev-parse -q --verify "refs/tags/$TAG" >/dev/null; then',
        'echo "Tag already exists: $TAG" >&2',
        "exit 1",
        "fi",
        'git tag -a "$TAG" -m "Project Time Manager CLI $TAG"',
        'git push origin "$TAG"',
    ] or tag.get("env") != {"TAG": "${{ inputs.tag }}"}
        or any(key in tag for key in ("if", "continue-on-error"))):
    fail("release.yml release tag must be created and pushed unconditionally")
verification_lines = [line.strip() for line in str(verification.get("run", "")).splitlines() if line.strip()]
if (verification_lines != [
        "cd dist",
        'version="${TAG#v}"',
        "archives=(*.tar.gz)",
        'test "${#archives[@]}" -eq 3',
        "for target in linux-amd64 linux-arm64 darwin-arm64; do",
        'archive="ptm-cli-${version}-${target}.tar.gz"',
        'test -f "$archive"',
        'contents="$(tar -tzf "$archive")"',
        'test "$(printf \'%s\\n\' "$contents" | LC_ALL=C sort)" = "$(printf \'ptm\\nptm-convert\\n\')"',
        'python3 ../scripts/verify-release-binaries.py "$archive" "$target"',
        "done",
        'expected="$(for target in linux-amd64 linux-arm64 darwin-arm64; do printf \'ptm-cli-%s-%s.tar.gz\\n\' "$version" "$target"; done | LC_ALL=C sort)"',
        'test "$(awk \'{print $2}\' SHA256SUMS | LC_ALL=C sort)" = "$expected"',
        "shasum -a 256 -c SHA256SUMS",
    ] or verification.get("env") != {"TAG": "${{ inputs.tag }}"}
        or release_steps.index(verification) + 1 != release_steps.index(tag)
        or release_steps.index(tag) + 1 != release_steps.index(publication)
        or any(key in verification for key in ("if", "continue-on-error"))):
    fail("release.yml release verification must check archives and checksums before the tag and release")
release_build_job = release_jobs.get("build", {})
if "validate-and-test" not in release_build_job.get("needs", []):
    fail("release build must depend on validate-and-test")
if "build" not in release_job.get("needs", []):
    fail("release must depend on the build artifacts")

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
