#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
name="hobby-online-20261208T193158Z-14.tar.age"
python3 /usr/local/bin/download-github-backup.py "${BACKUP_GITHUB_REPO:?}" "$name" "$tmp"
python3 - "$tmp/identity.txt" <<'PY'
import os,sys,pathlib,importlib.util
spec=importlib.util.spec_from_file_location('v','/usr/local/bin/verify-github-backup.py')
m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
p=pathlib.Path(sys.argv[1])
p.write_bytes(m.read_contents(os.environ['BACKUP_GITHUB_REPO'],'recovery/production-age-identity.txt',os.environ['GITHUB_TOKEN']))
p.chmod(0o600)
PY
/usr/local/bin/verify-hobby-backup "$tmp/$name" "$tmp/identity.txt"
mkdir -p "$tmp/restore"
age -d -i "$tmp/identity.txt" "$tmp/$name" | tar -xf - -C "$tmp/restore" --no-same-owner --no-same-permissions
echo RESTORED_PROFILE_READY
/usr/local/bin/tutor-mcp --profile hobby --data-dir "$tmp/restore/hobby" &
pid=$!
trap 'kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; rm -rf -- "$tmp"' EXIT
sleep 8
kill -0 "$pid"
echo RESTORED_TUTOR_PROCESS_ALIVE
wait "$pid"
