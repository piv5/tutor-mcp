#!/usr/bin/env bash
# Test environment only. Never point this script at a production volume.
set -Eeuo pipefail
umask 077
profile=/data/hobby
if [[ ! -f "$profile/keys.json" ]]; then
  mkdir -p "$profile"
  # Do not log init output: it may contain account bootstrap credentials.
  if ! /usr/local/bin/tutor-mcp init --profile hobby --data-dir "$profile" --public-url https://tutor-backup-test.example.org > /tmp/tutor-init.log 2>&1; then
    echo "TEST profile initialization failed; output withheld to protect secrets" >&2
    exit 1
  fi
  rm -f /tmp/tutor-init.log
  echo "Initialized disposable Tutor Hobby profile"
fi
if [[ ! -f /data/.github-restore-smoke-v2-passed ]]; then
  /usr/local/bin/railway-backup-smoke
  touch /data/.github-backup-smoke-passed
else
  echo "GITHUB_BACKUP_SMOKE_ALREADY_PASSED: skipping repeat upload"
fi
if [[ ! -f /data/.online-concurrent-v2-passed ]]; then
  /usr/local/bin/railway-online-smoke
  touch /data/.online-smoke-v1-passed
fi
exec /usr/local/bin/tutor-mcp --profile hobby --data-dir "$profile"
