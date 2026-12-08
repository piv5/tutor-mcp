#!/usr/bin/env bash
# Validate an encrypted Hobby backup in an isolated temporary directory.
# Does NOT replace, modify or restart the production Tutor service.
set -Eeuo pipefail
umask 077
if [[ $# -ne 2 ]]; then
  echo "Usage: $0 ARCHIVE.tar.age AGE_IDENTITY_FILE" >&2
  exit 2
fi
archive=$(realpath -- "$1")
identity=$(realpath -- "$2")
[[ -f "$archive" && -f "$identity" ]] || exit 1
for cmd in age tar sha256sum python3; do
  command -v "$cmd" >/dev/null || { echo "Missing dependency: $cmd" >&2; exit 1; }
done
if [[ -f "$archive.sha256" ]]; then
  (cd "$(dirname "$archive")" && sha256sum -c -- "$(basename "$archive").sha256")
else
  echo "WARNING: checksum sidecar not found" >&2
fi
tmpdir=$(mktemp -d)
trap 'rm -rf -- "$tmpdir"' EXIT
# Reject absolute paths, parent traversal and unexpected top-level names before extraction.
age -d -i "$identity" "$archive" | tar -tf - > "$tmpdir/entries.txt"
python3 - "$tmpdir/entries.txt" <<'PY'
import pathlib, sys
names = pathlib.Path(sys.argv[1]).read_text().splitlines()
if not names:
    raise SystemExit("Empty archive")
for name in names:
    p = pathlib.PurePosixPath(name)
    if p.is_absolute() or ".." in p.parts or not p.parts or p.parts[0] != "hobby":
        raise SystemExit(f"Unsafe archive entry: {name}")
print(f"Archive paths validated: {len(names)}")
PY
# Avoid symlink and hardlink attacks during extraction.
age -d -i "$identity" "$archive" | tar -tvf - > "$tmpdir/types.txt"
python3 - "$tmpdir/types.txt" <<'PY'
import pathlib, sys
for line in pathlib.Path(sys.argv[1]).read_text().splitlines():
    if line and line[0] not in "-d":
        raise SystemExit("Archive contains unsupported entry type (links/devices)")
PY
age -d -i "$identity" "$archive" | tar -xf - -C "$tmpdir" --no-same-owner --no-same-permissions
[[ -f "$tmpdir/hobby/keys.json" ]] || { echo "Missing keys.json" >&2; exit 1; }
python3 - "$tmpdir/hobby" <<'PY'
import pathlib, sqlite3, sys
root = pathlib.Path(sys.argv[1])
dbs = [p for p in root.rglob("*") if p.is_file() and p.suffix in (".db", ".sqlite", ".sqlite3")]
if not dbs:
    raise SystemExit("No recognized SQLite file; manual review required")
for path in dbs:
    uri = f"file:{path.as_posix()}?mode=ro"
    conn = sqlite3.connect(uri, uri=True)
    try:
        result = conn.execute("PRAGMA integrity_check").fetchone()[0]
        if result != "ok":
            raise SystemExit(f"Integrity failure for {path.name}: {result}")
        print(f"SQLite integrity OK: {path.name}")
    finally:
        conn.close()
print("Offline archive verification passed. Full Tutor application restore test is still required.")
PY
