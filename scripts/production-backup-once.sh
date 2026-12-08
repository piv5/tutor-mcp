#!/usr/bin/env bash
# Explicitly invoked, opt-in encrypted online backup of a single audited Hobby profile.
# Never persists plaintext snapshots to the Railway volume.
set -Eeuo pipefail
umask 077
profile=${TUTOR_PROFILE_DIR:-/data/hobby}
repo=${BACKUP_GITHUB_REPO:-piv5/tutor-mcp-backups}
recipient=${BACKUP_AGE_RECIPIENT:-}
[[ "$recipient" == age1* ]] || { echo "BACKUP_DISABLED: missing age recipient" >&2; exit 2; }
[[ -n "${GITHUB_TOKEN:-}" ]] || { echo "BACKUP_DISABLED: missing GitHub token" >&2; exit 2; }
[[ -d "$profile" && -f "$profile/keys.json" ]] || { echo "BACKUP_REFUSED: profile missing" >&2; exit 1; }
mapfile -t dbs < <(find "$profile" -maxdepth 1 -type f \( -name '*.db' -o -name '*.sqlite' -o -name '*.sqlite3' \) -print)
[[ ${#dbs[@]} -eq 1 ]] || { echo "BACKUP_REFUSED: expected exactly one SQLite database" >&2; exit 1; }
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
/usr/local/bin/backup-hobby-online "${dbs[0]}" "$profile/keys.json" "$tmp" "$recipient"
mapfile -t archives < <(find "$tmp" -maxdepth 1 -name '*.tar.age' -type f -print)
[[ ${#archives[@]} -eq 1 ]] || { echo "BACKUP_REFUSED: encrypted archive missing" >&2; exit 1; }
/usr/local/bin/upload-and-verify-hobby-backup "$repo" "${archives[0]}"
echo "PRODUCTION_BACKUP_UPLOAD_VERIFIED: remote encrypted archive checksum verified"
echo "LIMITATION: full application restore must be verified independently"
