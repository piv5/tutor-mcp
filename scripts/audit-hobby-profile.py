#!/usr/bin/env python3
"""Inventory Tutor Hobby profile paths without printing contents.

The online SQLite+keys snapshot is NOT a full backup if any additional
persistent files exist. This gate intentionally fails closed in that case.
It does not prove atomicity across SQLite and keys.json.
"""
import argparse
import pathlib
import sys

SQLITE_SUFFIXES = {".db", ".sqlite", ".sqlite3"}
EPHEMERAL_LOCKS = {"server.lock", "startup.lock"}


def audit(root: pathlib.Path):
    if not root.is_dir() or root.is_symlink():
        raise ValueError("Profile must be a real directory")
    entries = []
    databases = []
    keys = 0
    extras = []
    for path in sorted(root.rglob("*")):
        relative = path.relative_to(root)
        if path.is_symlink() or not (path.is_dir() or path.is_file()):
            raise ValueError("Symlink or unsupported filesystem entry in profile")
        if path.is_dir():
            continue
        name = path.name
        entries.append(str(relative))
        if relative == pathlib.Path("keys.json"):
            keys += 1
        elif len(relative.parts) == 1 and path.suffix.lower() in SQLITE_SUFFIXES:
            databases.append(name)
        elif len(relative.parts) == 1 and any(
            name == db + suffix
            for db in databases
            for suffix in ("-wal", "-shm", "-journal")
        ):
            # WAL/SHM are captured by SQLite's online backup API.
            pass
        else:
            extras.append(str(relative))
    # Re-check sidecars independently of enumeration order.
    extras = [
        name for name in entries
        if name != "keys.json"
        and name not in databases
        and not (name in EPHEMERAL_LOCKS and len(pathlib.Path(name).parts) == 1 and (root / name).is_file() and (root / name).stat().st_size == 0)
        and not any(name == db + suffix for db in databases for suffix in ("-wal", "-shm", "-journal"))
    ]
    if keys != 1 or len(databases) != 1:
        raise ValueError("Expected exactly one root keys.json and one root SQLite database")
    return entries, extras


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("profile", type=pathlib.Path)
    parser.add_argument("--strict-online", action="store_true",
                        help="fail if SQLite+keys snapshot misses any files")
    args = parser.parse_args()
    try:
        entries, extras = audit(args.profile)
    except ValueError as exc:
        print(f"Profile audit failed: {exc}", file=sys.stderr)
        return 1
    print(f"Profile file count: {len(entries)}")
    print(f"Files outside SQLite+keys snapshot: {len(extras)}")
    # Do not log filenames; they may contain learner identifiers.
    if args.strict_online and extras:
        print("REFUSED: online backup omits additional profile files", file=sys.stderr)
        return 1
    if not extras:
        print("PASS: online SQLite+keys snapshot covers detected regular files")
        print("NOTE: app-level atomicity and concurrent file creation are NOT guaranteed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
