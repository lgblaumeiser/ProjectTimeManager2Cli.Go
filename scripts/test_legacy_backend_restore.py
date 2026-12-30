#!/usr/bin/env python3

import os
import subprocess
import tempfile
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]


class LegacyBackendRestoreIsolationTest(unittest.TestCase):
    def test_symlinks_cannot_overwrite_external_file(self):
        for link_target in ("internal", "directory", "file"):
            with self.subTest(link_target=link_target), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                backend = root / "backend"
                internal = backend / "internal"
                backend.mkdir()
                (backend / "go.mod").write_text("module example.com/backend\n", encoding="utf-8")
                external = root / "external"
                external.mkdir()
                if link_target == "internal":
                    (external / "backup").mkdir()
                    internal.symlink_to(external, target_is_directory=True)
                    sentinel = external / "backup" / "legacy_converter_integration_test.go"
                else:
                    internal.mkdir()
                    sentinel = external / "legacy_converter_integration_test.go"
                sentinel.write_text("outside sentinel\n", encoding="utf-8")
                if link_target == "directory":
                    (internal / "backup").symlink_to(external, target_is_directory=True)
                elif link_target == "file":
                    backup = internal / "backup"
                    backup.mkdir()
                    (backup / sentinel.name).symlink_to(sentinel)

                binaries = root / "bin"
                binaries.mkdir()
                fake_go = binaries / "go"
                fake_go.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
                fake_go.chmod(0o755)
                env = os.environ | {"PTM_BACKEND_DIR": str(backend), "PATH": f"{binaries}:{os.environ['PATH']}"}
                result = subprocess.run([str(ROOT / "scripts" / "test-legacy-backend-restore.sh")],
                                        env=env, capture_output=True, text=True, check=False)
                self.assertNotEqual(result.returncode, 0, result.stdout)
                self.assertEqual(sentinel.read_text(encoding="utf-8"), "outside sentinel\n")

    def test_regular_backend_copy_is_accepted(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            backend = root / "backend"
            (backend / "internal" / "backup").mkdir(parents=True)
            (backend / "go.mod").write_text("module example.com/backend\n", encoding="utf-8")
            binaries = root / "bin"
            binaries.mkdir()
            fake_go = binaries / "go"
            fake_go.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
            fake_go.chmod(0o755)
            env = os.environ | {"PTM_BACKEND_DIR": str(backend), "PATH": f"{binaries}:{os.environ['PATH']}"}
            result = subprocess.run([str(ROOT / "scripts" / "test-legacy-backend-restore.sh")],
                                    env=env, capture_output=True, text=True, check=False)
            self.assertEqual(result.returncode, 0, result.stderr)


if __name__ == "__main__":
    unittest.main()