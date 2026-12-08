#!/usr/bin/env python3
"""Create a consistent SQLite snapshot for a Hobby profile while Tutor is running.

EXPERIMENTAL: SQLite snapshot consistency is guaranteed by sqlite3.backup(),
but application-level consistency with keys.json and other files is NOT guaranteed.
Do not deploy as an unattended production backup until the profile layout and
key-rotation behaviour have been audited.
"""
import argparse
import hashlib
import pathlib
import sqlite3
import sys
import tempfile


def digest(path: pathlib.Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def snapshot(source: pathlib.Path, destination: pathlib.Path, keys: pathlib.Path) -> None:
    if not source.is_file() or not keys.is_file():
        raise ValueError("Database or keys.json missing")
    if destination.exists():
        raise ValueError("Refusing to overwrite snapshot")
    before = digest(keys)
    with tempfile.TemporaryDirectory(dir=destination.parent) as temp:
        staging = pathlib.Path(temp) / "snapshot.sqlite"
        # Open source read-only; SQLite online backup handles WAL snapshots.
        src = sqlite3.connect(source.as_uri() + "?mode=ro", uri=True, timeout=30)
        dst = sqlite3.connect(str(staging))
        try:
            src.backup(dst, pages=128, sleep=0.1)
            result = dst.execute("PRAGMA integrity_check").fetchone()
            if result is None or result[0] != "ok":
                raise ValueError(f"SQLite integrity check failed: {result}")
        finally:
            dst.close()
            src.close()
        if digest(keys) != before:
            raise ValueError("keys.json changed during snapshot; discard and retry")
        staging.replace(destination)


def main() -> int:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--db", type=pathlib.Path, required=True)
    p.add_argument("--keys", type=pathlib.Path, required=True)
    p.add_argument("--output", type=pathlib.Path, required=True)
    args = p.parse_args()
    args.output.parent.mkdir(parents=True, exist_ok=True)
    try:
        snapshot(args.db.resolve(), args.output.resolve(), args.keys.resolve())
    except (ValueError, OSError, sqlite3.Error) as exc:
        print(f"Snapshot failed: {exc}", file=sys.stderr)
        return 1
    print("SQLite snapshot created and integrity-checked (not a full profile backup)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
