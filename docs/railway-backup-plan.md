# Railway Hobby backup plan (Mind Lab pilot)

Status: design only. No backup has been created or restored by this change.

## Current deployment

- Railway service `tutor-mcp`, profile `hobby`, `--data-dir /data/hobby`.
- Persistent volume mounted at `/data`.
- Hobby storage uses SQLite and profile encryption material (`keys.json`).
- Railway volume backup API is unavailable on the current non-Pro workspace.
- Production deploys from `ArnaudGuiovanna/tutor-mcp`, not this fork.

## Safety requirements

1. Never copy an open SQLite main database file alone. Use a consistent SQLite online backup or stop all writers before copying the entire profile, including WAL/SHM files.
2. Include `keys.json` and all other profile files in the backup; restore database and matching original keys together.
3. Encrypt **before** sending bytes outside the service. No unencrypted database, account credentials, or key files in Git, build logs, or public endpoints.
4. Store the encryption private key outside Railway and outside the backup destination. Document a recovery test before calling the backup strategy complete.
5. Retain at least one previous known-good backup. Verify checksum, decryptability and SQLite integrity in an isolated environment. Never test restore over production.
6. Use explicit authorization, least-privilege destination credentials, retention rules and an idempotent backup identifier.

## Proposed implementation

- Add an operator-triggered backup command or short-lived one-off job that reads the existing Hobby profile without exposing it through the public MCP endpoint.
- Use SQLite's online backup API for a consistent database snapshot, then package the snapshot and required non-database profile files including `keys.json`.
- Encrypt the archive using a public recipient key (for example `age`); upload the encrypted artifact to a private object store with limited write-only credentials.
- Record only non-sensitive metadata: timestamp, artifact ID, ciphertext SHA-256, size and upload outcome.
- Test a restore into a separate isolated volume with the matching Tutor MCP binary/version, checking `/ready`, login and a known learner domain.

## Blockers to resolve before implementation

- Inspect the precise Hobby profile layout and SQLite filename(s) in the deployed revision, including any files updated concurrently with the database.
- Choose an encrypted object-storage destination and define credential handling and retention policy.
- Confirm how the one-off backup command can access the live Railway volume without deploying untested code or stopping production.
- Decide whether to use a brief maintenance window for full profile consistency instead of online snapshotting.

## Acceptance criteria

- Encrypted artifact exists outside the Railway volume and has a verified checksum.
- Restored copy passes SQLite integrity check and loads the same learner ID, domain, mastery values and a known assessment interaction.
- Production data remains unchanged throughout the restore test.
- A second backup can be produced and restored using documented steps.
