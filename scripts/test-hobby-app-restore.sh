#!/usr/bin/env bash
# End-to-end application recovery smoke test, disposable data only.
set -Eeuo pipefail
umask 077
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
tmp=$(mktemp -d)
server_pid=""
cleanup() {
  if [[ -n "$server_pid" ]]; then kill "$server_pid" 2>/dev/null || true; wait "$server_pid" 2>/dev/null || true; fi
  rm -rf -- "$tmp"
}
trap cleanup EXIT
for cmd in go age age-keygen curl python3; do command -v "$cmd" >/dev/null || exit 1; done
mkdir -p "$tmp/original" "$tmp/backup" "$tmp/restored"
(cd "$root" && go build -o "$tmp/tutor-mcp" .)
"$tmp/tutor-mcp" init --profile hobby --data-dir "$tmp/original/hobby" --public-url https://tutor.example.org > "$tmp/init.log" 2>&1 || {
  echo "Tutor init failed; diagnostic error categories:" >&2
  python3 - "$tmp/init.log" <<'PY'
import pathlib, re, sys
lines=pathlib.Path(sys.argv[1]).read_text(errors="replace").splitlines()
print(f"init output: {len(lines)} lines")
for line in lines:
    if True:
        line = re.sub(r"https?://\\S+", "[URL]", line)
        line = re.sub(r"(?i)(token|secret|password|invitation|key)\\s*[:=]\\s*\\S+", r"\\1=[REDACTED]", line)
        print(line[:220])
PY
  exit 1;
}
[[ -f "$tmp/original/hobby/keys.json" ]] || { echo "Tutor did not create keys.json" >&2; exit 1; }
# Add a synthetic learner-like record to the actual initialized SQLite database.
# This is a disposable persistence marker, not a Tutor API learner event.
python3 - "$tmp/original/hobby" <<'PY'
import pathlib, sqlite3, sys
root=pathlib.Path(sys.argv[1])
candidates=[p for p in root.rglob("*") if p.is_file() and p.suffix.lower() in (".db",".sqlite",".sqlite3")]
assert len(candidates)==1, f"Expected exactly one initialized SQLite DB, found {len(candidates)}"
with sqlite3.connect(candidates[0]) as db:
    db.execute("CREATE TABLE backup_recovery_probe (id TEXT PRIMARY KEY, response TEXT NOT NULL)")
    db.execute("INSERT INTO backup_recovery_probe VALUES (?,?)", ("spanish-a1", "¿Tiene una bolsa más pequeña?"))
print("Created disposable learning-response marker in initialized Tutor SQLite DB")
PY
age-keygen -o "$tmp/identity.txt" > /dev/null 2>&1
recipient=$(age-keygen -y "$tmp/identity.txt")
TUTOR_WRITERS_STOPPED=I_CONFIRMED_ALL_WRITERS_STOPPED bash "$root/scripts/backup-hobby-offline.sh" "$tmp/original/hobby" "$tmp/backup" "$recipient"
archive=$(find "$tmp/backup" -name '*.tar.age' -print -quit)
bash "$root/scripts/verify-hobby-backup.sh" "$archive" "$tmp/identity.txt"
age -d -i "$tmp/identity.txt" "$archive" | tar -xf - -C "$tmp/restored" --no-same-owner --no-same-permissions
python3 - "$tmp/restored/hobby" <<'PY'
import pathlib,sqlite3,sys
root=pathlib.Path(sys.argv[1])
candidates=[p for p in root.rglob("*") if p.is_file() and p.suffix.lower() in (".db",".sqlite",".sqlite3")]
assert len(candidates)==1, f"Expected one restored SQLite DB, got {len(candidates)}"
with sqlite3.connect(candidates[0]) as db:
    actual=db.execute("SELECT response FROM backup_recovery_probe WHERE id=?",("spanish-a1",)).fetchone()
    assert actual==("¿Tiene una bolsa más pequeña?",), "Synthetic learner-response marker lost"
    assert db.execute("PRAGMA integrity_check").fetchone()[0]=="ok"
print("PASS: synthetic learner-response marker survives restoration")
PY
# The app should start with the original keys and DB, with no re-init.
PORT=39173 "$tmp/tutor-mcp" --profile hobby --data-dir "$tmp/restored/hobby" > "$tmp/server.log" 2>&1 &
server_pid=$!
ready=0
for i in $(seq 1 40); do
  if curl -fsS --max-time 2 http://127.0.0.1:39173/ready > /dev/null 2>&1; then ready=1; break; fi
  if ! kill -0 "$server_pid" 2>/dev/null; then break; fi
  sleep 0.5
done
if [[ "$ready" != 1 ]]; then echo "Restored Tutor server did not become ready; logs intentionally withheld" >&2; exit 1; fi
echo "PASS: real Tutor Hobby initialized, backed up, restored and /ready succeeded"
echo "NOT TESTED: authenticated login and actual learner evidence"
