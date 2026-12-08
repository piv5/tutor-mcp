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
mkdir -p "$tmp/hobby/nested"
printf 'additional profile state\n' > "$tmp/hobby/nested/state.txt"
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
# Full offline profile must retain additional files, not just SQLite and keys.
age -d -i "$tmp/identity.txt" "$archive" | tar -xOf - hobby/nested/state.txt | grep -Fx "additional profile state"

# Negative tests: backup must fail unless writers were explicitly stopped.
if env -u TUTOR_WRITERS_STOPPED bash "$root/scripts/backup-hobby-offline.sh" "$tmp/hobby" "$tmp/backups" "$recipient" > "$tmp/negative.log" 2>&1; then
  echo "FAIL: backup allowed without stopped-writer confirmation" >&2
  exit 1
fi
# Negative tests: a wrong identity must not decrypt the backup.
age-keygen -o "$tmp/wrong-identity.txt" > "$tmp/wrong-keygen.log" 2>&1
if bash "$root/scripts/verify-hobby-backup.sh" "$archive" "$tmp/wrong-identity.txt" > "$tmp/negative.log" 2>&1; then
  echo "FAIL: verification accepted an incorrect identity" >&2
  exit 1
fi
# Negative tests: tampered ciphertext must fail checksum validation.
cp "$archive" "$tmp/backups/tampered.tar.age"
cp "$archive.sha256" "$tmp/backups/tampered.tar.age.sha256"
printf 'corruption' >> "$tmp/backups/tampered.tar.age"
if bash "$root/scripts/verify-hobby-backup.sh" "$tmp/backups/tampered.tar.age" "$tmp/identity.txt" > "$tmp/negative.log" 2>&1; then
  echo "FAIL: verification accepted corrupted ciphertext" >&2
  exit 1
fi
echo "PASS: safety negative tests"
echo "PASS: encrypted backup and isolated SQLite integrity test"
echo "NOT TESTED: GitHub upload, Railway access, full application restore"
