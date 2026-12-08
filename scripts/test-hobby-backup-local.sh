#!/usr/bin/env bash
# End-to-end local smoke test with disposable data and disposable age keys.
# Does not touch Railway, GitHub or production user data.
set -Eeuo pipefail
umask 077
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
for cmd in age age-keygen bash python3 sha256sum tar; do
  command -v "$cmd" >/dev/null || { echo "Missing test dependency: $cmd" >&2; exit 1; }
done
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
mkdir -p "$tmp/hobby" "$tmp/backups"
printf '{"test_only":true}\n' > "$tmp/hobby/keys.json"
python3 - "$tmp/hobby" <<'PY'
import sqlite3,sys,pathlib
p=pathlib.Path(sys.argv[1])/"pilot.db"
c=sqlite3.connect(p)
c.execute("CREATE TABLE evidence (id INTEGER PRIMARY KEY, answer TEXT)")
c.execute("INSERT INTO evidence(answer) VALUES ('¿Tiene una bolsa más pequeña?')")
c.commit()
c.close()
PY
age-keygen -o "$tmp/identity.txt" > "$tmp/keygen.log" 2>&1
recipient=$(age-keygen -y "$tmp/identity.txt")
TUTOR_WRITERS_STOPPED=I_CONFIRMED_ALL_WRITERS_STOPPED \
  bash "$root/scripts/backup-hobby-offline.sh" "$tmp/hobby" "$tmp/backups" "$recipient"
archive=$(find "$tmp/backups" -name '*.tar.age' -type f -print -quit)
[[ -n "$archive" ]] || { echo "Backup not created" >&2; exit 1; }
bash "$root/scripts/verify-hobby-backup.sh" "$archive" "$tmp/identity.txt"
echo "PASS: encrypted backup and isolated SQLite integrity test"
echo "NOT TESTED: GitHub upload, Railway access, full application restore"
