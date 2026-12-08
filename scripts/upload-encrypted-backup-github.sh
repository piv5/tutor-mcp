#!/usr/bin/env bash
# Upload an already encrypted backup to a separate PRIVATE GitHub repository.
# Requires: curl, python3, sha256sum, GITHUB_TOKEN (fine-grained Contents: write).
set -Eeuo pipefail
umask 077
if [[ $# -ne 2 ]]; then
  echo "Usage: GITHUB_TOKEN=... $0 OWNER/PRIVATE_REPO /path/to/backup.tar.age" >&2
  exit 2
fi
repo=$1
archive=$2
[[ "$repo" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]] || exit 2
[[ "$archive" == *.tar.age && -s "$archive" ]] || { echo "Expected nonempty .tar.age file" >&2; exit 1; }
[[ -n "${GITHUB_TOKEN:-}" ]] || { echo "GITHUB_TOKEN required" >&2; exit 1; }
for cmd in curl python3 sha256sum; do command -v "$cmd" >/dev/null || exit 1; done
archive=$(realpath -- "$archive")
# GitHub Contents API limit: reject anything over 90 MiB (base64 overhead).
bytes=$(wc -c < "$archive")
(( bytes <= 90 * 1024 * 1024 )) || { echo "Too large for GitHub Contents API" >&2; exit 1; }
api="https://api.github.com/repos/$repo"
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
code=$(curl -sS -o "$tmp/repo.json" -w '%{http_code}' -H "Authorization: Bearer $GITHUB_TOKEN" -H "Accept: application/vnd.github+json" "$api")
[[ "$code" == 200 ]] || { echo "Cannot access destination repository (HTTP $code)" >&2; exit 1; }
python3 - "$tmp/repo.json" <<'PY'
import json,sys
data=json.load(open(sys.argv[1]))
if not data.get("private"):
    raise SystemExit("Refusing to upload: destination repository is not private")
PY
name=$(basename -- "$archive")
sha=$(sha256sum "$archive" | cut -d' ' -f1)
# Upload archive and checksum separately. Failure of either upload returns nonzero.
for kind in archive checksum; do
  if [[ "$kind" == archive ]]; then
    path=$archive
    remote="backups/$name"
  else
    printf '%s  %s\n' "$sha" "$name" > "$tmp/$name.sha256"
    path="$tmp/$name.sha256"
    remote="backups/$name.sha256"
  fi
  # Ensure we never overwrite an existing backup.
  status=$(curl -sS -o "$tmp/existing.json" -w '%{http_code}' -H "Authorization: Bearer $GITHUB_TOKEN" -H "Accept: application/vnd.github+json" "$api/contents/$remote")
  [[ "$status" == 404 ]] || { echo "Destination already exists or inaccessible: $remote (HTTP $status)" >&2; exit 1; }
  python3 - "$path" "$remote" "$tmp/payload.json" <<'PY'
import base64,json,pathlib,sys
src,remote,dest=sys.argv[1:]
payload={"message":"backup: add encrypted Tutor MCP artifact","content":base64.b64encode(pathlib.Path(src).read_bytes()).decode()}
pathlib.Path(dest).write_text(json.dumps(payload))
PY
  status=$(curl -sS -o "$tmp/upload.json" -w '%{http_code}' -X PUT \
    -H "Authorization: Bearer $GITHUB_TOKEN" \
    -H "Accept: application/vnd.github+json" \
    -H "Content-Type: application/json" \
    --data-binary @"$tmp/payload.json" "$api/contents/$remote")
  [[ "$status" == 201 ]] || { echo "Upload failed for $remote (HTTP $status)" >&2; exit 1; }
  echo "Uploaded $remote"
done
echo "Ciphertext SHA-256: $sha"
echo "Upload complete. Verify download and decryption separately."
