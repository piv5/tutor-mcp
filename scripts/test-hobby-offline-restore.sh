#!/usr/bin/env bash
# Full-profile file restoration test on disposable data only.
set -Eeuo pipefail
umask 077
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
mkdir -p "$tmp/hobby/nested" "$tmp/backups" "$tmp/restored"
printf '{"test_only":true}\n' > "$tmp/hobby/keys.json"
printf 'state preserved\n' > "$tmp/hobby/nested/state.txt"
python3 - "$tmp/hobby" <<'PY'
import sqlite3,sys,pathlib
p=pathlib.Path(sys.argv[1])/"pilot.sqlite"
with sqlite3.connect(p) as c:
    c.execute("CREATE TABLE evidence(id INTEGER PRIMARY KEY, answer TEXT)")
    c.execute("INSERT INTO evidence(answer) VALUES ('¿Tiene una bolsa más pequeña?')")
PY
age-keygen -o "$tmp/identity.txt" > /dev/null 2>&1
recipient=$(age-keygen -y "$tmp/identity.txt")
TUTOR_WRITERS_STOPPED=I_CONFIRMED_ALL_WRITERS_STOPPED \
  bash "$root/scripts/backup-hobby-offline.sh" "$tmp/hobby" "$tmp/backups" "$recipient"
archive=$(find "$tmp/backups" -name '*.tar.age' -print -quit)
bash "$root/scripts/verify-hobby-backup.sh" "$archive" "$tmp/identity.txt"
age -d -i "$tmp/identity.txt" "$archive" | tar -xf - -C "$tmp/restored" --no-same-owner --no-same-permissions
python3 - "$tmp/hobby" "$tmp/restored/hobby" <<'PY'
import hashlib,pathlib,sqlite3,sys
source,restored=map(pathlib.Path,sys.argv[1:])
def inventory(root):
    return {str(p.relative_to(root)):hashlib.sha256(p.read_bytes()).hexdigest()
            for p in root.rglob("*") if p.is_file()}
assert inventory(source)==inventory(restored), "Full profile files differ after restore"
with sqlite3.connect(restored/"pilot.sqlite") as db:
    assert db.execute("PRAGMA integrity_check").fetchone()[0]=="ok"
    assert db.execute("SELECT answer FROM evidence").fetchone()[0]=="¿Tiene una bolsa más pequeña?"
print("PASS: complete disposable profile restored byte-for-byte, SQLite query verified")
print("NOT TESTED: actual Tutor MCP account login, encryption keys, Railway or production restore")
PY
