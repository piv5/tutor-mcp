#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
repo="${BACKUP_GITHUB_REPO:?}"
name="hobby-online-20261208T193158Z-14.tar.age"
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
python3 /usr/local/bin/download-github-backup.py "$repo" "$name" "$tmp"
python3 - "$repo" "$tmp/identity.txt" <<'PY'
import os,sys,pathlib,importlib.util
spec=importlib.util.spec_from_file_location('v','/usr/local/bin/verify-github-backup.py')
m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
repo,out=sys.argv[1:]
data=m.read_contents(repo,'recovery/production-age-identity.txt',os.environ['GITHUB_TOKEN'])
pathlib.Path(out).write_bytes(data)
os.chmod(out,0o600)
print('RESTORE_IDENTITY_FETCH_PASS')
PY
/usr/local/bin/verify-hobby-backup "$tmp/$name" "$tmp/identity.txt"
echo RESTORE_DECRYPT_SQLITE_PASS
# Keep the service alive after the isolated check.
sleep 3600
