#!/usr/bin/env python3
"""Disposable integration tests for the online SQLite snapshot prototype."""
import importlib.util
import pathlib
import sqlite3
import tempfile
import threading
import time
import unittest

MODULE = pathlib.Path(__file__).with_name("snapshot-sqlite-online.py")
spec = importlib.util.spec_from_file_location("snapshot_sqlite_online", MODULE)
mod = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mod)


class SnapshotTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = pathlib.Path(self.temp.name)
        self.db = self.root / "tutor.sqlite"
        self.keys = self.root / "keys.json"
        self.keys.write_text('{"pilot":true}', encoding="utf-8")
        with sqlite3.connect(self.db) as c:
            c.execute("PRAGMA journal_mode=WAL")
            c.execute("CREATE TABLE evidence(id INTEGER PRIMARY KEY, answer TEXT)")
            c.execute("INSERT INTO evidence(answer) VALUES ('initial')")
        self.out = self.root / "snapshot.sqlite"

    def test_online_backup_with_concurrent_writes(self):
        stop = threading.Event()
        errors = []

        def writer():
            try:
                with sqlite3.connect(self.db, timeout=5) as c:
                    while not stop.is_set():
                        c.execute("INSERT INTO evidence(answer) VALUES ('concurrent')")
                        c.commit()
                        time.sleep(0.002)
            except Exception as exc:
                errors.append(exc)

        thread = threading.Thread(target=writer)
        thread.start()
        try:
            mod.snapshot(self.db, self.out, self.keys)
        finally:
            stop.set()
            thread.join(timeout=10)
        self.assertFalse(thread.is_alive())
        self.assertEqual(errors, [])
        with sqlite3.connect(self.out) as c:
            self.assertEqual(c.execute("PRAGMA integrity_check").fetchone()[0], "ok")
            self.assertGreaterEqual(c.execute("SELECT COUNT(*) FROM evidence").fetchone()[0], 1)

    def test_refuse_overwrite(self):
        self.out.write_bytes(b"do not replace")
        with self.assertRaisesRegex(ValueError, "overwrite"):
            mod.snapshot(self.db, self.out, self.keys)
        self.assertEqual(self.out.read_bytes(), b"do not replace")

    def test_missing_keys(self):
        self.keys.unlink()
        with self.assertRaisesRegex(ValueError, "missing"):
            mod.snapshot(self.db, self.out, self.keys)
        self.assertFalse(self.out.exists())

    def test_detect_key_change(self):
        original = mod.digest
        calls = [0]

        def digest_with_change(path):
            calls[0] += 1
            if calls[0] == 2:
                self.keys.write_text('{"pilot":false}', encoding="utf-8")
            return original(path)

        mod.digest = digest_with_change
        try:
            with self.assertRaisesRegex(ValueError, "changed"):
                mod.snapshot(self.db, self.out, self.keys)
        finally:
            mod.digest = original
        self.assertFalse(self.out.exists())


if __name__ == "__main__":
    unittest.main()
