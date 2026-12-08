#!/usr/bin/env python3
import base64
import hashlib
import importlib.util
import pathlib
import sys
import unittest
from unittest.mock import patch

source = pathlib.Path(__file__).with_name("verify-github-backup.py")
spec = importlib.util.spec_from_file_location("backup_verifier", source)
mod = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mod)


class RemoteBackupVerifierTest(unittest.TestCase):
    def setUp(self):
        self.repo = "owner/private-repo"
        self.name = "tutor-hobby-test.tar.age"
        self.payload = b"age-encryption.org/v1\n" + b"x" * 100
        self.checksum = hashlib.sha256(self.payload).hexdigest()
        self.objects = {
            f"/repos/{self.repo}": {"private": True},
            f"/repos/{self.repo}/contents/backups/{self.name}": {
                "type": "file", "size": len(self.payload),
                "encoding": "base64",
                "content": base64.b64encode(self.payload).decode(),
            },
            f"/repos/{self.repo}/contents/backups/{self.name}.sha256": {
                "type": "file",
                "size": len(f"{self.checksum}  {self.name}\n"),
                "encoding": "base64",
                "content": base64.b64encode(f"{self.checksum}  {self.name}\n".encode()).decode(),
            },
        }

    def run_verification(self):
        with patch.object(mod, "get_json", side_effect=lambda path, token: self.objects[path]):
            with patch.object(mod.os.environ, "get", return_value="dummy"):
                with patch.object(sys, "argv", ["verify", self.repo, self.name]):
                    mod.main()

    def test_valid(self):
        self.run_verification()

    def test_corrupted_archive(self):
        obj = self.objects[f"/repos/{self.repo}/contents/backups/{self.name}"]
        obj["content"] = base64.b64encode(b"z" * len(self.payload)).decode()
        with self.assertRaisesRegex(ValueError, "SHA-256 mismatch"):
            self.run_verification()

    def test_public_repo_refused(self):
        self.objects[f"/repos/{self.repo}"]["private"] = False
        with self.assertRaisesRegex(ValueError, "not private"):
            self.run_verification()

    def test_wrong_size(self):
        self.objects[f"/repos/{self.repo}/contents/backups/{self.name}"]["size"] += 1
        with self.assertRaisesRegex(ValueError, "size mismatch"):
            self.run_verification()

    def test_bad_checksum_format(self):
        obj = self.objects[f"/repos/{self.repo}/contents/backups/{self.name}.sha256"]
        raw = b"not a checksum"
        obj["size"] = len(raw)
        obj["content"] = base64.b64encode(raw).decode()
        with self.assertRaisesRegex(ValueError, "Malformed checksum"):
            self.run_verification()


if __name__ == "__main__":
    unittest.main()
