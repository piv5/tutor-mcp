#!/usr/bin/env python3
"""Verify that a private GitHub backup archive and its checksum match.

Does not decrypt the backup or prove that Tutor can restore it.
Requires GITHUB_TOKEN with read access to repository contents.
"""
import base64
import hashlib
import json
import os
import re
import sys
import urllib.error
import urllib.request

API = "https://api.github.com"
MAX_ARCHIVE_BYTES = 90 * 1024 * 1024


def get_json(path, token):
    request = urllib.request.Request(
        API + path,
        headers={
            "Authorization": "Bearer " + token,
            "Accept": "application/vnd.github+json",
            "X-GitHub-Api-Version": "2022-11-28",
            "User-Agent": "tutor-mcp-backup-verifier",
        },
    )
    with urllib.request.urlopen(request, timeout=60) as response:
        return json.load(response)


def read_contents(repo, path, token):
    meta = get_json(f"/repos/{repo}/contents/{path}", token)
    if meta.get("type") != "file":
        raise ValueError("Not a regular GitHub file")
    size = meta.get("size")
    if not isinstance(size, int) or size > MAX_ARCHIVE_BYTES:
        raise ValueError("Archive exceeds verification size limit")
    if meta.get("encoding") == "base64" and isinstance(meta.get("content"), str):
        payload = base64.b64decode(meta["content"])
    else:
        sha = meta.get("sha", "")
        if not re.fullmatch(r"[a-f0-9]{40}", sha):
            raise ValueError("Missing Git blob SHA")
        blob = get_json(f"/repos/{repo}/git/blobs/{sha}", token)
        if blob.get("encoding") != "base64":
            raise ValueError("Unsupported Git blob encoding")
        payload = base64.b64decode(blob["content"])
    if len(payload) != size:
        raise ValueError("Remote file size mismatch")
    return payload


def main():
    if len(sys.argv) != 3:
        raise SystemExit("Usage: GITHUB_TOKEN=... verify-github-backup.py OWNER/REPO ARCHIVE_NAME.tar.age")
    repo, name = sys.argv[1:]
    if not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", repo):
        raise SystemExit("Invalid repository")
    if not re.fullmatch(r"[A-Za-z0-9_.-]+\.tar\.age", name):
        raise SystemExit("Invalid archive name")
    token = os.environ.get("GITHUB_TOKEN")
    if not token:
        raise SystemExit("GITHUB_TOKEN is required")
    info = get_json(f"/repos/{repo}", token)
    if info.get("private") is not True:
        raise ValueError("Backup destination is not private")
    checksum_file = read_contents(repo, f"backups/{name}.sha256", token).decode("ascii")
    match = re.fullmatch(r"([a-f0-9]{64})  " + re.escape(name) + r"\n?", checksum_file)
    if not match:
        raise ValueError("Malformed checksum file")
    archive = read_contents(repo, f"backups/{name}", token)
    if hashlib.sha256(archive).hexdigest() != match.group(1):
        raise ValueError("Remote archive SHA-256 mismatch")
    print(f"PASS: remote encrypted archive verified ({len(archive)} bytes)")
    print("NOTE: decryption and application restore NOT tested")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, urllib.error.URLError, json.JSONDecodeError) as error:
        print(f"Verification failed: {type(error).__name__}", file=sys.stderr)
        sys.exit(1)
