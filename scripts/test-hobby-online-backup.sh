#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
mkdir -p "$tmp/profile" "$tmp/backup"
printf '{"test_only":true}\n' > "$tmp/profile/keys.json"
python3 - "$tmp/profile" <<'PY'
import sqlite3,sys,pathlib
p=pathlib.Path(sys.argv[1])/"pilot.sqlite"
with sqlite3.connect(p) as db:
    db.execute("PRAGMA journal_mode=WAL")
    db.execute("CREATE TABLE evidence(id INTEGER PRIMARY KEY, answer TEXT)")
    db.execute("INSERT INTO evidence(answer) VALUES ('pilot')")
PY
age-keygen -o "$tmp/identity.txt" > /dev/null 2>&1
recipient=$(age-keygen -y "$tmp/identity.txt")
bash "$root/scripts/backup-hobby-online.sh" "$tmp/profile/pilot.sqlite" "$tmp/profile/keys.json" "$tmp/backup" "$recipient"
archive=$(find "$tmp/backup" -name '*.tar.age' -print -quit)
[[ -n "$archive" ]] || { echo "No archive" >&2; exit 1; }
bash "$root/scripts/verify-hobby-backup.sh" "$archive" "$tmp/identity.txt"
echo "PASS: online SQLite and keys snapshot encrypted and verified"
echo "NOT TESTED: real Tutor MCP profile, production upload, complete restore"

# Negative test: an extra learner file must make the online snapshot refuse.
mkdir -p "$tmp/profile/learners"
printf '{"test_only":true}\n' > "$tmp/profile/learners/learner-state.json"
before=$(find "$tmp/backup" -name '*.tar.age' | wc -l)
if bash "$root/scripts/backup-hobby-online.sh" "$tmp/profile/pilot.sqlite" "$tmp/profile/keys.json" "$tmp/backup" "$recipient" > "$tmp/rejected.log" 2>&1; then
  echo "FAIL: online snapshot accepted an incomplete profile" >&2
  exit 1
fi
after=$(find "$tmp/backup" -name '*.tar.age' | wc -l)
[[ "$before" -eq "$after" ]] || { echo "FAIL: rejected backup left an archive" >&2; exit 1; }
echo "PASS: online snapshot refuses additional learner files"
