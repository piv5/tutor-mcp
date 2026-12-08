#!/usr/bin/env bash
# Start Tutor first. Back up after startup and then every 24 hours, best effort.
# Backup failures never terminate Tutor. Persistent profile remains on /data.
set -Eeuo pipefail

interval=${BACKUP_INTERVAL_SECONDS:-86400}
delay=${BACKUP_STARTUP_DELAY_SECONDS:-30}
[[ "$interval" =~ ^[0-9]+$ && "$interval" -ge 300 ]] || { echo "Invalid BACKUP_INTERVAL_SECONDS" >&2; exit 2; }
[[ "$delay" =~ ^[0-9]+$ ]] || { echo "Invalid BACKUP_STARTUP_DELAY_SECONDS" >&2; exit 2; }

/usr/local/bin/tutor-mcp --profile hobby --data-dir /data/hobby &
tutor_pid=$!
backup_pid=""
shutdown() {
  if [[ -n "$backup_pid" ]]; then kill "$backup_pid" 2>/dev/null || true; fi
  kill -TERM "$tutor_pid" 2>/dev/null || true
}
trap shutdown TERM INT
(
  sleep "$delay"
  while kill -0 "$tutor_pid" 2>/dev/null; do
    echo "PRODUCTION_BACKUP_BEGIN"
    if /usr/local/bin/production-backup-once; then
      echo "PRODUCTION_BACKUP_SUCCESS"
    else
      echo "PRODUCTION_BACKUP_FAILED: Tutor remains running" >&2
    fi
    sleep "$interval"
  done
) &
backup_pid=$!
set +e
wait "$tutor_pid"
status=$?
set -e
if [[ -n "$backup_pid" ]]; then kill "$backup_pid" 2>/dev/null || true; fi
wait "$backup_pid" 2>/dev/null || true
exit "$status"
