#!/usr/bin/env bash
# Production Tutor supervisor: start serving first, then make one best-effort encrypted backup.
# Backup failure must never stop the live Tutor server.
set -Eeuo pipefail
/usr/local/bin/tutor-mcp --profile hobby --data-dir /data/hobby &
tutor_pid=$!
backup_pid=""
shutdown() {
  if [[ -n "$backup_pid" ]]; then kill "$backup_pid" 2>/dev/null || true; fi
  kill -TERM "$tutor_pid" 2>/dev/null || true
}
trap shutdown TERM INT
(
  sleep "${BACKUP_STARTUP_DELAY_SECONDS:-30}"
  if kill -0 "$tutor_pid" 2>/dev/null; then
    echo "PRODUCTION_BACKUP_BEGIN"
    if /usr/local/bin/production-backup-once; then
      echo "PRODUCTION_BACKUP_SUCCESS"
    else
      echo "PRODUCTION_BACKUP_FAILED: Tutor remains running" >&2
    fi
  fi
) &
backup_pid=$!
set +e
wait "$tutor_pid"
status=$?
set -e
if [[ -n "$backup_pid" ]]; then kill "$backup_pid" 2>/dev/null || true; fi
wait "$backup_pid" 2>/dev/null || true
exit "$status"
