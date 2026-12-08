#!/usr/bin/env bash
# Upload an already encrypted backup, then verify the remote ciphertext.
# This script does NOT create a snapshot or stop Tutor writers.
# GITHUB_TOKEN must have access to the private backup repository.
set -Eeuo pipefail
umask 077

if [[ $# -ne 2 ]]; then
  echo "Usage: GITHUB_TOKEN=... $0 OWNER/PRIVATE_REPO /path/to/backup.tar.age" >&2
  exit 2
fi
repo=$1
archive=$2
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
[[ -f "$archive" && -s "$archive" && "$archive" == *.tar.age ]] || {
  echo "Missing or invalid encrypted archive" >&2
  exit 1
}
[[ -n "${GITHUB_TOKEN:-}" ]] || {
  echo "GITHUB_TOKEN is required" >&2
  exit 1
}
[[ -f "$archive.sha256" ]] || {
  echo "Local SHA-256 sidecar missing" >&2
  exit 1
}
command -v sha256sum >/dev/null
(
  cd -- "$(dirname -- "$archive")"
  sha256sum --check --status -- "$(basename -- "$archive").sha256"
) || {
  echo "Local encrypted archive checksum failed" >&2
  exit 1
}

bash "$root/upload-encrypted-backup-github.sh" "$repo" "$archive"
python3 "$root/verify-github-backup.py" "$repo" "$(basename -- "$archive")"
echo "PASS: encrypted archive uploaded and independently verified on GitHub"
echo "NOTE: this does not verify decryption or application-level restoration"
