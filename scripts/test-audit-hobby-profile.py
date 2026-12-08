#!/usr/bin/env python3
import importlib.util
import pathlib
import tempfile
import unittest

spec = importlib.util.spec_from_file_location(
    "profile_audit", pathlib.Path(__file__).with_name("audit-hobby-profile.py"))
mod = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mod)


class AuditTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = pathlib.Path(self.temp.name)
        (self.root / "keys.json").write_text("{}")
        (self.root / "tutor.sqlite").write_bytes(b"fixture")

    def test_only_db_and_keys(self):
        files, extras = mod.audit(self.root)
        self.assertEqual(len(files), 2)
        self.assertEqual(extras, [])

    def test_wal_sidecars(self):
        (self.root / "tutor.sqlite-wal").write_bytes(b"wal")
        (self.root / "tutor.sqlite-shm").write_bytes(b"shm")
        self.assertEqual(mod.audit(self.root)[1], [])

    def test_nested_learner_file_is_detected(self):
        (self.root / "memory").mkdir()
        (self.root / "memory" / "learner.json").write_text("{}")
        self.assertEqual(len(mod.audit(self.root)[1]), 1)

    def test_extra_root_file_is_detected(self):
        (self.root / "state.json").write_text("{}")
        self.assertEqual(len(mod.audit(self.root)[1]), 1)

    def test_empty_process_locks_ignored(self):
        (self.root / "server.lock").touch()
        (self.root / "startup.lock").touch()
        self.assertEqual(mod.audit(self.root)[1], [])

    def test_nonempty_process_lock_refused(self):
        (self.root / "server.lock").write_text("unexpected")
        self.assertEqual(mod.audit(self.root)[1], ["server.lock"])

    def test_symlink_refused(self):
        (self.root / "link").symlink_to(self.root / "keys.json")
        with self.assertRaisesRegex(ValueError, "Symlink"):
            mod.audit(self.root)

    def test_missing_keys_refused(self):
        (self.root / "keys.json").unlink()
        with self.assertRaisesRegex(ValueError, "exactly one"):
            mod.audit(self.root)


if __name__ == "__main__":
    unittest.main()
