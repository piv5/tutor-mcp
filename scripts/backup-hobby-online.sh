#!/usr/bin/env bash
# Experimental online backup: SQLite snapshot + stable keys.json, encrypted with age.
# NOT a full profile backup; only use after auditing all Hobby profile files.
set -Eeuo pipefail
umask 077

usage() {
  echo "Usage: $0 <source.sqlite> <keys.json> <output-directory> <age-recipient>" >&2
  exit 2
}
[[ $# -eq 4 ]] || usage
source_db=$1
source_keys=$2
output_dir=$3
recipient=$4
script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
for cmd in python3 age tar sha256sum mktemp; do
  command -v "$cmd" >/dev/null || { echo "Missing dependency: $cmd" >&2; exit 1; }
done
[[ -f "$source_db" && -f "$source_keys" ]] || { echo "Source database or keys missing" >&2; exit 1; }
[[ "$recipient" == age1* ]] || { echo "Invalid age recipient" >&2; exit 1; }
# Fail closed when this SQLite+keys snapshot would omit other profile files.
# Require both inputs in the same profile directory.
profile_dir=$(cd -- "$(dirname -- "$source_db")" && pwd -P)
keys_dir=$(cd -- "$(dirname -- "$source_keys")" && pwd -P)
[[ "$profile_dir" == "$keys_dir" && "$(basename -- "$source_keys")" == "keys.json" ]] || {
  echo "SQLite database and keys.json must share one profile directory" >&2
  exit 1
}
python3 "$script_dir/audit-hobby-profile.py" "$profile_dir" --strict-online || {
  echo "Refusing incomplete online profile backup" >&2
  exit 1
}
mkdir -p "$output_dir"
output_dir=$(cd "$output_dir" && pwd)
staging=$(mktemp -d)
archive=""
cleanup() {
  rm -rf -- "$staging"
  if [[ -n "$archive" && ! -f "$archive.sha256" ]]; then
    rm -f -- "$archive"
  fi
}
trap cleanup EXIT
mkdir -p "$staging/hobby"
# Capture key bytes first and compare source hashes after snapshot.
cp -- "$source_keys" "$staging/hobby/keys.json"
key_before=$(sha256sum "$staging/hobby/keys.json" | cut -d' ' -f1)
python3 "$script_dir/snapshot-sqlite-online.py" \
  --db "$source_db" --keys "$source_keys" --output "$staging/hobby/$(basename "$source_db")"
# Check again after the snapshot, in case another profile file appeared.
python3 "$script_dir/audit-hobby-profile.py" "$profile_dir" --strict-online || {
  echo "Profile changed during snapshot; refusing incomplete backup" >&2
  exit 1
}
key_after=$(sha256sum "$source_keys" | cut -d' ' -f1)
[[ "$key_before" == "$key_after" ]] || { echo "keys.json changed; refusing backup" >&2; exit 1; }
# Avoid creating the archive if the destination already exists.
stamp=$(date -u +%Y%m%dT%H%M%SZ)
archive="$output_dir/hobby-online-$stamp-$$.tar.age"
[[ ! -e "$archive" ]] || { echo "Archive already exists" >&2; exit 1; }
tar -C "$staging" -cf - hobby | age -r "$recipient" -o "$archive"
sha256sum "$archive" > "$archive.sha256"
echo "Created encrypted SQLite+keys snapshot: $archive"
echo "LIMITATION: profile files other than SQLite and keys.json are not included"
