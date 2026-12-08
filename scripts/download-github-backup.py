#!/usr/bin/env python3
"""Download encrypted archive from a private GitHub repository after SHA256 verification."""
import hashlib
import pathlib
import re
import sys
import importlib.util
spec = importlib.util.spec_from_file_location('backup_verifier', pathlib.Path(__file__).with_name('verify-github-backup.py'))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)
get_json, read_contents = module.get_json, module.read_contents

def main():
    if len(sys.argv) != 4:
        raise SystemExit("Usage: download-github-backup.py OWNER/REPO ARCHIVE.tar.age DESTINATION_DIR")
    repo, name, destination = sys.argv[1:]
    if not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", repo):
        raise SystemExit("Invalid repository")
    if not re.fullmatch(r"[A-Za-z0-9_.-]+\.tar\.age", name):
        raise SystemExit("Invalid archive")
    import os
    token = os.environ.get("GITHUB_TOKEN")
    if not token:
        raise SystemExit("GITHUB_TOKEN missing")
    if get_json(f"/repos/{repo}", token).get("private") is not True:
        raise SystemExit("Destination is not private")
    checksum = read_contents(repo, f"backups/{name}.sha256", token).decode("ascii")
    match = re.fullmatch(r"([a-f0-9]{64})  " + re.escape(name) + r"\n?", checksum)
    if not match:
        raise SystemExit("Malformed remote checksum")
    data = read_contents(repo, f"backups/{name}", token)
    if hashlib.sha256(data).hexdigest() != match.group(1):
        raise SystemExit("Remote checksum mismatch")
    output = pathlib.Path(destination)
    output.mkdir(parents=True, exist_ok=True)
    file = output / name
    with file.open("xb") as stream:
        os.chmod(file, 0o600)
        stream.write(data)
    print("GITHUB_DOWNLOAD_PASS: encrypted archive downloaded and verified")

if __name__ == "__main__":
    main()
