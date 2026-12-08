# First production Hobby backup: guarded runbook

Status: PLAN ONLY. No production backup exists. Do not execute automatically.

## Verified environment
- Railway project amusing-perception; service tutor-mcp; production.
- Persistent volume mounted at /data, Hobby profile /data/hobby.
- The production service currently builds from ArnaudGuiovanna/tutor-mcp main, not this feature branch.
- Railway built-in volume backups are Pro-only on this workspace.
- GitHub Actions cannot directly mount the production Railway volume.
- Available Railway integration does not expose a production shell. Its fork_exec is limited to already-created environment forks.
- The encrypted archive destination is private piv5/tutor-mcp-backups. Its privacy and key-management risks must be reviewed.

## Non-negotiable gates
1. Confirm with operator the maintenance window and whether a brief outage is acceptable. A generic 'yes' to planning is NOT authorization to stop production.
2. Identify an actually supported way to execute a command with the **production** volume mounted, without detaching, replacing or deleting it. Do not infer this from fork_exec.
3. Test that access path in an isolated environment first; ensure no exposure of keys.json, learner data, archive plaintext or credentials to public logs.
4. Choose one consistency mode:
   - Offline: stop Tutor AND all other writers; prove they have stopped, then archive the entire profile; or
   - Online: implement an application-consistent snapshot that includes all required files and coordinates key rotation.
5. Produce encrypted archive using a separately secured age recipient, compute checksum, upload off Railway, verify remote byte count and checksum.
6. In a separate isolated environment, decrypt, restore, start the **same Tutor version**, verify /ready and authenticated access to known learner evidence.
7. Only then mark the backup successful. Preserve a clear rollback path and restore normal production service.
8. Enable scheduled backups only after a full successful rehearsal and alert on missed/failed jobs.

## Important limits of existing scripts
- backup-hobby-offline.sh does NOT stop writers; its environment guard is an operator assertion, not a proof.
- backup-hobby-online.sh snapshots SQLite and keys.json but NOT all other profile files and does not guarantee app-level consistency.
- verify-hobby-backup.sh is not a full application-level restore or login check.
- upload-encrypted-backup-github.sh is a prototype and has not been validated against production-size archives or GitHub token permissions.
- An age private key stored beside encrypted backups in the same private repository weakens confidentiality; do not treat this as strong independent encryption.

## Stop conditions
Abort if production volume access is unclear, writes cannot be safely quiesced, a backup contains secrets in logs, the upload cannot be verified, or restored learner data cannot be read. Never delete or overwrite the original volume as part of this test.
