#!/usr/bin/env bash
# Offline, encrypted backup of a stopped Tutor MCP hobby profile.
# This script MUST run where the profile directory is mounted.
# It does not stop Tutor or upload anything.
set -Eeuo pipefail
umask 077

usage() {
  echo "Usage: $0 PROFILE_DIR OUTPUT_DIR AGE_RECIPIENT" >&2
  echo "Example: $0 /data/hobby /secure/backups age1..." >&2
  exit 2
}
[[ $# -eq 3 ]] || usage
profile=$1
output=$2
recipient=$3
[[ -d "$profile" && -f "$profile/keys.json" ]] || { echo "Missing profile or keys.json" >&2; exit 1; }
[[ "$recipient" == age1* ]] || { echo "Expected an age X25519 public recipient" >&2; exit 1; }
command -v age >/dev/null || { echo "age is required" >&2; exit 1; }
command -v tar >/dev/null || { echo "tar is required" >&2; exit 1; }
command -v sha256sum >/dev/null || { echo "sha256sum is required" >&2; exit 1; }

# Do not attempt to infer that SQLite is idle from a missing -wal file.
# Operator must stop all writers first; this is a hard precondition.
if [[ "${TUTOR_WRITERS_STOPPED:-}" != "I_CONFIRMED_ALL_WRITERS_STOPPED" ]]; then
  echo "Refusing: stop Tutor and all writers, then set TUTOR_WRITERS_STOPPED=I_CONFIRMED_ALL_WRITERS_STOPPED" >&2
  exit 1
fi

mkdir -p -- "$output"
profile=$(cd -- "$profile" && pwd -P)
output=$(cd -- "$output" && pwd -P)
case "$output/" in "$profile/"*) echo "Output must not be inside the profile" >&2; exit 1;; esac
case "$profile/" in "$output/"*) echo "Profile must not be inside output" >&2; exit 1;; esac

name="tutor-hobby-$(date -u +%Y%m%dT%H%M%SZ)-$$"
tmp="$output/.$name.age.partial"
dest="$output/$name.tar.age"
trap 'rm -f -- "$tmp"' EXIT

# Tar the *entire* stopped profile, including keys.json, WAL and SHM.
# No plaintext tar archive is ever written to disk by this script.
tar -C "$(dirname "$profile")" -cf - -- "$(basename "$profile")" \
  | age -r "$recipient" -o "$tmp"
[[ -s "$tmp" ]] || { echo "Encrypted archive is empty" >&2; exit 1; }
mv -n -- "$tmp" "$dest"
sha256sum -- "$dest" > "$dest.sha256"
echo "Encrypted backup: $dest"
echo "Checksum: $dest.sha256"
echo "WARNING: backup is local only; move it off the Railway volume and test restore."
