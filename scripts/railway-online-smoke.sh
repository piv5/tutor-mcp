#!/usr/bin/env bash
# Isolated live-server online snapshot test, never touches /data/hobby.
set -Eeuo pipefail
umask 077
tmp=$(mktemp -d)
pid=""
cleanup() {
  if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
  rm -rf "$tmp"
}
trap cleanup EXIT
mkdir -p "$tmp/profile" "$tmp/backup" "$tmp/restored"
if ! /usr/local/bin/tutor-mcp init --profile hobby --data-dir "$tmp/profile/hobby" --public-url https://online-smoke.example.org > "$tmp/init.log" 2>&1; then
  echo "ONLINE_SMOKE_FAIL: init failed (sensitive output withheld)" >&2; exit 1
fi
python3 - "$tmp/profile/hobby" <<'PY'
import pathlib,sqlite3,sys
p=pathlib.Path(sys.argv[1])
dbs=[x for x in p.iterdir() if x.is_file() and x.suffix in (".db",".sqlite",".sqlite3")]
assert len(dbs)==1
with sqlite3.connect(dbs[0]) as db:
    db.execute("CREATE TABLE online_smoke_marker (value TEXT NOT NULL)")
    db.execute("INSERT INTO online_smoke_marker VALUES (?)",("live-server-check",))
PY
PORT=39174 /usr/local/bin/tutor-mcp --profile hobby --data-dir "$tmp/profile/hobby" > "$tmp/server.log" 2>&1 &
pid=$!
ready=0
for i in $(seq 1 40); do
  if curl -fsS --max-time 2 http://127.0.0.1:39174/ready > /dev/null 2>&1; then ready=1; break; fi
  kill -0 "$pid" 2>/dev/null || break
  sleep 0.5
done
[[ "$ready" == 1 ]] || { echo "ONLINE_SMOKE_FAIL: test server not ready" >&2; exit 1; }
db=$(find "$tmp/profile/hobby" -maxdepth 1 -type f \( -name '*.db' -o -name '*.sqlite' -o -name '*.sqlite3' \) -print -quit)
age-keygen -o "$tmp/identity" > "$tmp/age.log" 2>&1
recipient=$(age-keygen -y "$tmp/identity")
# Concurrent SQLite writes simulate persistence traffic while the real server is running.
python3 - "$db" <<'PY' > "$tmp/writer.log" 2>&1 &
import sqlite3,sys,time
with sqlite3.connect(sys.argv[1],timeout=10) as db:
    db.execute("CREATE TABLE concurrent_backup_events (seq INTEGER PRIMARY KEY, payload TEXT)")
    for i in range(150):
        db.execute("INSERT INTO concurrent_backup_events VALUES (?,?)",(i,"test-only"))
        db.commit()
        time.sleep(0.005)
PY
writer_pid=$!
bash /usr/local/bin/backup-hobby-online "$db" "$tmp/profile/hobby/keys.json" "$tmp/backup" "$recipient" > "$tmp/backup.log" 2>&1 || {
  echo "ONLINE_SMOKE_REFUSED: profile audit or snapshot failed; no unsafe backup accepted" >&2
  python3 - "$tmp/profile/hobby" <<'PY'
import pathlib,sys
root=pathlib.Path(sys.argv[1])
for p in sorted(root.rglob("*")):
    if p.is_file():
        name=p.name
        if name=="keys.json": kind="keys"
        elif p.suffix in (".db",".sqlite",".sqlite3"): kind="sqlite"
        elif name.endswith(("-wal","-shm","-journal")): kind="sqlite-sidecar"
        else: kind="other"
        print("ONLINE_PROFILE_FILE: type="+kind+" depth="+str(len(p.relative_to(root).parts))+" bytes="+str(p.stat().st_size)+( " filename="+name if kind=="other" and p.stat().st_size==0 else ""),file=sys.stderr)
PY
  grep -E "Profile file count:|Files outside SQLite|REFUSED:|Profile audit failed:|Expected exactly|Source database|SQLite database|Missing dependency|Profile changed|keys.json changed" "$tmp/backup.log" | head -12 >&2 || true
  exit 1
}
wait "$writer_pid" || { echo "ONLINE_CONCURRENT_FAIL: writer failed" >&2; exit 1; }
archive=$(find "$tmp/backup" -name '*.tar.age' -print -quit)
bash /usr/local/bin/verify-hobby-backup "$archive" "$tmp/identity" > "$tmp/verify.log" 2>&1
age -d -i "$tmp/identity" "$archive" | tar -xf - -C "$tmp/restored" --no-same-owner --no-same-permissions
python3 - "$tmp/restored/hobby" <<'PY'
import pathlib,sqlite3,sys
p=pathlib.Path(sys.argv[1])
assert (p/"keys.json").is_file()
dbs=[x for x in p.iterdir() if x.is_file() and x.suffix in (".db",".sqlite",".sqlite3")]
assert len(dbs)==1
with sqlite3.connect(dbs[0]) as db:
    assert db.execute("SELECT value FROM online_smoke_marker").fetchone()==("live-server-check",)
    assert db.execute("PRAGMA integrity_check").fetchone()[0]=="ok"
    rows=db.execute("SELECT seq FROM concurrent_backup_events ORDER BY seq").fetchall()
    assert rows and rows==[(i,) for i in range(len(rows))]
PY
echo "ONLINE_SMOKE_PASS: snapshot while real Tutor server running; encrypted restore and marker verified"
echo "ONLINE_CONCURRENT_PASS: restored snapshot has consistent contiguous committed SQLite writes"
echo "ONLINE_SMOKE_LIMIT: no app-level atomicity guarantee; no real learner API write"
