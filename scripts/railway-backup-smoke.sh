#!/usr/bin/env bash
# Real Railway container smoke test; disposable data, never production profile.
set -Eeuo pipefail
umask 077
root=$(mktemp -d /tmp/tutor-backup-smoke.XXXXXX)
trap 'rm -rf -- "$root"' EXIT
mkdir -p "$root/source/hobby" "$root/archives" "$root/restored"
# Initialize a second, isolated profile while the main service is not started.
if ! /usr/local/bin/tutor-mcp init --profile hobby --data-dir "$root/source/hobby" --public-url https://backup-smoke.example.org > "$root/init.log" 2>&1; then
  echo "BACKUP_SMOKE_FAIL: isolated init failed (details withheld)" >&2
  exit 1
fi
python3 - "$root/source/hobby" <<'PY'
import pathlib,sqlite3,sys
p=pathlib.Path(sys.argv[1])
dbs=[x for x in p.rglob("*") if x.is_file() and x.suffix in (".db",".sqlite",".sqlite3")]
assert len(dbs)==1, "Expected one test database"
with sqlite3.connect(dbs[0]) as db:
    db.execute("CREATE TABLE backup_smoke_marker (value TEXT NOT NULL)")
    db.execute("INSERT INTO backup_smoke_marker VALUES (?)",("spanish-a1-test-only",))
PY
age-keygen -o "$root/identity.txt" > "$root/age.log" 2>&1
recipient=$(age-keygen -y "$root/identity.txt")
TUTOR_WRITERS_STOPPED=I_CONFIRMED_ALL_WRITERS_STOPPED bash /usr/local/bin/backup-hobby-offline "$root/source/hobby" "$root/archives" "$recipient" > "$root/backup.log"
archive=$(find "$root/archives" -maxdepth 1 -name '*.tar.age' -print -quit)
[[ -n "$archive" ]] || { echo "BACKUP_SMOKE_FAIL: missing encrypted archive" >&2; exit 1; }
bash /usr/local/bin/verify-hobby-backup "$archive" "$root/identity.txt" > "$root/verify.log"
age -d -i "$root/identity.txt" "$archive" | tar -xf - -C "$root/restored" --no-same-owner --no-same-permissions
python3 - "$root/restored/hobby" <<'PY'
import pathlib,sqlite3,sys
p=pathlib.Path(sys.argv[1])
assert (p/"keys.json").is_file(), "Missing restored keys"
dbs=[x for x in p.rglob("*") if x.is_file() and x.suffix in (".db",".sqlite",".sqlite3")]
assert len(dbs)==1, "Expected one restored database"
with sqlite3.connect(dbs[0]) as db:
    assert db.execute("SELECT value FROM backup_smoke_marker").fetchone()==("spanish-a1-test-only",)
    assert db.execute("PRAGMA integrity_check").fetchone()[0]=="ok"
PY
echo "BACKUP_SMOKE_PASS: encrypted backup, checksum, decrypt, full-profile restore, SQLite integrity and marker verified"
# Only disposable encrypted test profile is uploaded.
[[ -n "${GITHUB_TOKEN:-}" ]] || { echo "GITHUB_BACKUP_SMOKE_FAIL: token missing" >&2; exit 1; }
bash /usr/local/bin/upload-encrypted-backup-github piv5/tutor-mcp-backups "$archive" > "$root/upload.log" 2>&1 || { echo "GITHUB_BACKUP_SMOKE_FAIL: upload failed" >&2; exit 1; }
python3 /usr/local/bin/verify-github-backup.py piv5/tutor-mcp-backups "$(basename "$archive")" > "$root/remote-verify.log" 2>&1 || { echo "GITHUB_BACKUP_SMOKE_FAIL: remote verification failed" >&2; exit 1; }
echo "GITHUB_BACKUP_SMOKE_PASS: encrypted disposable archive uploaded and remotely verified"
mkdir -p "$root/download" "$root/remote-restored"
python3 /usr/local/bin/download-github-backup.py piv5/tutor-mcp-backups "$(basename "$archive")" "$root/download" > "$root/download.log" 2>&1 || { echo "GITHUB_RESTORE_FAIL: remote download failed" >&2; exit 1; }
remote_archive="$root/download/$(basename "$archive")"
age -d -i "$root/identity.txt" "$remote_archive" | tar -xf - -C "$root/remote-restored" --no-same-owner --no-same-permissions
python3 - "$root/remote-restored/hobby" <<'PY'
import pathlib,sqlite3,sys
p=pathlib.Path(sys.argv[1])
assert (p/"keys.json").is_file()
dbs=[x for x in p.rglob("*") if x.is_file() and x.suffix in (".db",".sqlite",".sqlite3")]
assert len(dbs)==1
with sqlite3.connect(dbs[0]) as db:
    assert db.execute("SELECT value FROM backup_smoke_marker").fetchone()==("spanish-a1-test-only",)
    assert db.execute("PRAGMA integrity_check").fetchone()[0]=="ok"
PY
echo "GITHUB_RESTORE_PASS: downloaded archive decrypted and restored with intact marker"
echo "BACKUP_SMOKE_SCOPE: disposable profile only; encrypted test artifact in private GitHub; no production volume"
