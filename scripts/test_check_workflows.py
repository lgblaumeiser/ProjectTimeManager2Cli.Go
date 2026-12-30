#!/usr/bin/env python3

import gzip
import hashlib
import io
import os
import shutil
import subprocess
import tarfile
import tempfile
import unittest
from pathlib import Path

import yaml


ROOT = Path(__file__).resolve().parents[1]


class WorkflowChecksTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.build_directory = tempfile.TemporaryDirectory()
        cls.addClassCleanup(cls.build_directory.cleanup)
        cls.binaries = {}
        for target in ("linux-amd64", "linux-arm64", "darwin-arm64", "darwin-amd64"):
            goos, goarch = target.split("-")
            env = os.environ | {"GOOS": goos, "GOARCH": goarch, "CGO_ENABLED": "0"}
            cls.binaries[target] = {}
            for name, package in (("ptm", "./"), ("ptm-convert", "./cmd/ptm-convert")):
                output = Path(cls.build_directory.name) / f"{target}-{name}"
                flags = "-s -w -X main.version=1.2.3" if name == "ptm" else "-s -w"
                subprocess.run(["go", "build", "-trimpath", f"-ldflags={flags}", "-o", str(output), package], cwd=ROOT, env=env, check=True)
                cls.binaries[target][name] = output.read_bytes()

    def test_published_archive_validation_rejects_decoys(self):
        release = yaml.safe_load((ROOT / ".github" / "workflows" / "release.yml").read_text(encoding="utf-8"))
        steps = release["jobs"]["release"]["steps"]
        verification = next((step for step in steps if step.get("name") == "Verify release archives"), None)
        self.assertIsNotNone(verification, "release must verify the downloaded archives")
        scenarios = ("valid", "missing_converter", "decoy_archive", "bad_checksum", "truncated_gzip", "broken_tar",
                 "text_ptm", "text_convert", "symlink_ptm", "symlink_convert", "nonexecutable",
                 "wrong_arch_ptm", "wrong_arch_convert", "wrong_format", "renamed_ptm")
        for scenario in scenarios:
            with self.subTest(scenario=scenario), tempfile.TemporaryDirectory() as directory:
                dist = Path(directory) / "dist"
                dist.mkdir()
                scripts = Path(directory) / "scripts"
                scripts.mkdir()
                shutil.copy(ROOT / "scripts" / "verify-release-binaries.py", scripts)
                names = [f"ptm-cli-1.2.3-{target}.tar.gz" for target in ("linux-amd64", "linux-arm64", "darwin-arm64")]
                if scenario == "decoy_archive":
                    names.append("ptm-cli-1.2.3-decoy.tar.gz")
                checksums = []
                for name in names:
                    archive = dist / name
                    target = next((target for target in self.binaries if name.endswith(f"{target}.tar.gz")), "linux-amd64")
                    with tarfile.open(archive, "w:gz", compresslevel=1) as tar:
                        members = ["ptm", "ptm-convert"]
                        if scenario in ("missing_converter", "decoy_archive") and name.endswith("linux-amd64.tar.gz"):
                            members.remove("ptm-convert")
                        for member in members:
                            entry = tarfile.TarInfo(member)
                            data = self.binaries[target][member]
                            if target == "linux-amd64":
                                if scenario == f"text_{'convert' if member == 'ptm-convert' else 'ptm'}":
                                    data = b"not an executable"
                                if scenario == f"symlink_{'convert' if member == 'ptm-convert' else 'ptm'}":
                                    entry.type = tarfile.SYMTYPE
                                    entry.linkname = "elsewhere"
                                    data = b""
                                if scenario == f"wrong_arch_{'convert' if member == 'ptm-convert' else 'ptm'}":
                                    data = self.binaries["linux-arm64"][member]
                                if scenario == "wrong_format":
                                    data = self.binaries["darwin-arm64"][member]
                                if scenario == "renamed_ptm" and member == "ptm-convert":
                                    data = self.binaries[target]["ptm"]
                            entry.size = len(data)
                            entry.mode = 0o644 if scenario == "nonexecutable" and member == "ptm" else 0o755
                            tar.addfile(entry, io.BytesIO(data))
                    if scenario == "truncated_gzip" and name.endswith("linux-amd64.tar.gz"):
                        archive.write_bytes(archive.read_bytes()[:-8])
                    if scenario == "broken_tar" and name.endswith("linux-amd64.tar.gz"):
                        payload = bytearray(gzip.decompress(archive.read_bytes()))
                        payload[0] ^= 1
                        archive.write_bytes(gzip.compress(payload))
                    digest = hashlib.sha256(archive.read_bytes()).hexdigest()
                    checksums.append(f"{digest}  {name}\n")
                if scenario == "bad_checksum":
                    checksums[0] = f"{'0' * 64}  {names[0]}\n"
                (dist / "SHA256SUMS").write_text("".join(checksums), encoding="utf-8")
                env = os.environ | {"TAG": "v1.2.3"}
                result = subprocess.run(["bash", "-eo", "pipefail", "-c", verification["run"]], cwd=directory,
                                        env=env, capture_output=True, text=True, check=False)
                if scenario == "valid":
                    self.assertEqual(result.returncode, 0, result.stderr)
                    repeated = subprocess.run(["bash", "-eo", "pipefail", "-c", verification["run"]], cwd=directory,
                                              env=env, capture_output=True, text=True, check=False)
                    self.assertEqual(repeated.returncode, 0, repeated.stderr)
                else:
                    self.assertNotEqual(result.returncode, 0, scenario)
                    if scenario == "renamed_ptm":
                        self.assertIn("incorrect or missing Go program identity", result.stderr)

    def test_binary_validation_rejects_bad_members_on_every_target(self):
        wrong_targets = {"linux-amd64": "linux-arm64", "linux-arm64": "linux-amd64", "darwin-arm64": "darwin-amd64"}
        validator = ROOT / "scripts" / "verify-release-binaries.py"
        for target, wrong_target in wrong_targets.items():
            for member in ("ptm", "ptm-convert"):
                for defect in ("text", "symlink", "wrong_arch", "wrong_program", "missing_buildinfo"):
                    with self.subTest(target=target, member=member, defect=defect), tempfile.TemporaryDirectory() as directory:
                        archive = Path(directory) / "release.tar.gz"
                        with tarfile.open(archive, "w:gz", compresslevel=1) as tar:
                            for name in ("ptm", "ptm-convert"):
                                entry = tarfile.TarInfo(name)
                                entry.mode = 0o755
                                data = self.binaries[target][name]
                                if name == member:
                                    if defect == "text":
                                        data = b"not an executable"
                                    elif defect == "symlink":
                                        entry.type = tarfile.SYMTYPE
                                        entry.linkname = "elsewhere"
                                        data = b""
                                    elif defect == "wrong_program":
                                        other = "ptm" if name == "ptm-convert" else "ptm-convert"
                                        data = self.binaries[target][other]
                                    elif defect == "missing_buildinfo":
                                        marker = b"\xff Go buildinf:"
                                        self.assertIn(marker, data)
                                        data = data.replace(marker, b"\x00" * len(marker))
                                    else:
                                        data = self.binaries[wrong_target][name]
                                entry.size = len(data)
                                tar.addfile(entry, io.BytesIO(data))
                        result = subprocess.run(["python3", str(validator), str(archive), target], capture_output=True, text=True, check=False)
                        self.assertNotEqual(result.returncode, 0, result.stdout)
                        if defect in ("wrong_program", "missing_buildinfo"):
                            self.assertIn("incorrect or missing Go program identity", result.stderr)

    def test_release_uses_portable_checksum_command(self):
        release = (ROOT / ".github" / "workflows" / "release.yml").read_text(encoding="utf-8")
        self.assertIn('shasum -a 256 "ptm-cli-${version}-${GOOS}-${GOARCH}.tar.gz"', release)
        self.assertNotIn("sha256sum ", release)

    def test_workflows_run_python_checks_and_verify_before_tag(self):
        for workflow, job in (("ci.yml", "check"), ("release.yml", "validate-and-test")):
            with self.subTest(workflow=workflow):
                data = yaml.safe_load((ROOT / ".github" / "workflows" / workflow).read_text(encoding="utf-8"))
                steps = data["jobs"][job]["steps"]
                for command in ("python3 scripts/check-workflows.py", "python3 -m unittest discover -s scripts -p 'test_*.py'"):
                    matches = [step for step in steps if step.get("run", "").strip() == command]
                    self.assertEqual(len(matches), 1, command)
                    self.assertNotIn("if", matches[0])
                    self.assertNotIn("continue-on-error", matches[0])

        release = yaml.safe_load((ROOT / ".github" / "workflows" / "release.yml").read_text(encoding="utf-8"))
        steps = release["jobs"]["release"]["steps"]
        names = [step.get("name") for step in steps]
        self.assertLess(names.index("Verify release archives"), names.index("Create and push release tag"))
        self.assertLess(names.index("Create and push release tag"), names.index("Create GitHub Release"))

    def test_required_release_and_ci_guards(self):
        cases = (
            ("ci.yml", "repository: lgblaumeiser/ProjectTimeManager2.Go", "repository: example/other", "backend once"),
            ("ci.yml", "ref: d71887d7d9867f8b3fc5722201237196e93fc1e0", "ref: main", "full commit ID"),
            ("ci.yml", "run: scripts/test-legacy-backend-restore.sh", "run: echo skipped", "restore test"),
            ("ci.yml", "run: python3 scripts/check-workflows.py", "run: echo skipped", "Python checks"),
            ("ci.yml", "run: python3 -m unittest discover -s scripts -p 'test_*.py'", "run: echo skipped", "Python checks"),
            ("ci.yml", "go build -trimpath -o ptm-convert ./cmd/ptm-convert", "echo skipped", "converter build"),
            ("release.yml", "run: scripts/test-legacy-backend-restore.sh", "run: echo skipped", "restore test"),
            ("release.yml", "run: python3 scripts/check-workflows.py", "run: echo skipped", "Python checks"),
            ("release.yml", "run: python3 -m unittest discover -s scripts -p 'test_*.py'", "run: echo skipped", "Python checks"),
            ("release.yml", "go build -trimpath -o ptm-convert ./cmd/ptm-convert", "echo skipped", "converter build"),
            ("release.yml", 'tar -czf "dist/${output}" ptm ptm-convert', 'tar -czf "dist/${output}" ptm', "both ptm and ptm-convert"),
            ("release.yml", 'tar -czf "dist/${output}" ptm ptm-convert', 'tar -czf "dist/${output}" ptm\n          tar -czf dist/decoy.tar.gz ptm ptm-convert', "archive"),
            ("release.yml", 'tar -czf "dist/${output}" ptm ptm-convert', 'tar -czf dist/decoy.tar.gz ptm ptm-convert', "archive"),
            ("release.yml", 'tar -czf "dist/${output}" ptm ptm-convert', 'tar -czf "dist/${output}" ptm ptm-convert\n\n      - name: Replace archive\n        run: tar -czf dist/ptm-cli-broken.tar.gz ptm', "archive"),
            ("release.yml", 'output="ptm-cli-${version}-${GOOS}-${GOARCH}.tar.gz"', 'output="decoy.tar.gz"', "archive"),
            ("release.yml", "            dist/*.tar.gz\n            dist/*.sha256", "            dist/decoy.tar.gz\n            dist/*.sha256", "artifact"),
            ("release.yml", "            dist/*.tar.gz\n            dist/SHA256SUMS", "            dist/other/*.tar.gz\n            dist/SHA256SUMS", "release"),
            ("release.yml", "- name: Verify release archives", "- name: Skip release verification", "release verification"),
            ("release.yml", 'contents="$(tar -tzf "$archive")"', "true", "release verification"),
            ("release.yml", 'python3 ../scripts/verify-release-binaries.py "$archive" "$target"', "true", "release verification"),
            ("release.yml", "      - name: Create and push release tag\n", "      - name: Create and push release tag\n        continue-on-error: true\n", "release tag"),
            ("release.yml", "      - name: Create GitHub Release", "      - name: Replace archive\n        run: echo skipped\n\n      - name: Create GitHub Release", "release verification"),
            ("ci.yml", "runner: macos-26", "runner: macos-14", "macOS arm64 runner"),
            ("release.yml", "runner: macos-26", "runner: macos-14", "macOS arm64 runner"),
        )
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            workflows = root / ".github" / "workflows"
            scripts = root / "scripts"
            workflows.mkdir(parents=True)
            scripts.mkdir()
            for name in ("check-workflows.py", "release-notes.sh"):
                shutil.copy(ROOT / "scripts" / name, scripts / name)
            originals = {name: (ROOT / ".github" / "workflows" / name).read_text(encoding="utf-8")
                         for name in ("ci.yml", "release.yml")}
            for name, contents in originals.items():
                (workflows / name).write_text(contents, encoding="utf-8")

            def check():
                return subprocess.run(["python3", str(scripts / "check-workflows.py")], capture_output=True, text=True, check=False)

            baseline = check()
            self.assertEqual(baseline.returncode, 0, baseline.stderr)
            for name, original, replacement, expected in cases:
                with self.subTest(workflow=name, guard=expected):
                    self.assertEqual(originals[name].count(original), 1)
                    (workflows / name).write_text(originals[name].replace(original, replacement), encoding="utf-8")
                    try:
                        result = check()
                        self.assertNotEqual(result.returncode, 0)
                        self.assertIn(expected, result.stderr)
                    finally:
                        (workflows / name).write_text(originals[name], encoding="utf-8")

                    text = originals["release.yml"]
                    start = text.index("      - name: Create and push release tag\n")
                    end = text.index("      - name: Create GitHub Release\n", start)
                    tag = text[start:end]
                    text = text[:start] + text[end:]
                    text = text.replace("      - name: Verify release archives\n", tag + "      - name: Verify release archives\n")
                    (workflows / "release.yml").write_text(text, encoding="utf-8")
                    result = check()
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn("release verification", result.stderr)


if __name__ == "__main__":
    unittest.main()