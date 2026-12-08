# Tutor MCP Hobby backup guarantees (prototype)

This document distinguishes **tested properties** from **unproven properties**.
Do not enable unattended production backups on the strength of the prototype alone.

## Tested by disposable CI fixtures

- Offline archive encryption with age and SHA-256 integrity verification.
- Offline full-profile file restore from a synthetic fixture.
- Real Tutor MCP binary initialization and readiness after an encrypted fixture restore.
- Online SQLite snapshot through Python sqlite3.backup(), including concurrent WAL writes.
- Online snapshot encrypted with age and checked using the archive verifier.
- Fail-closed detection of additional files outside root SQLite + keys.json.
- Refusal when keys.json hash differs across snapshot.
- GitHub upload and remote checksum verification scripts have local/mock tests; **no real production GitHub upload verified**.

## Limitations and production blockers

1. **Not application-atomic.** SQLite backup and keys.json copy are separate operations. A hash comparison does not prevent an application-level race, including transient key rotation.
2. **Profile coverage is heuristic.** The current audit recognizes one root SQLite file and keys.json, plus SQLite sidecars. Other profile files are rejected. It does not prove that the profile has no files created and deleted between scans.
3. **No production file access.** The current Railway scratch image has no shell or backup tools, and the integration cannot read its live volume.
4. **No verified end-to-end remote restore.** GitHub upload and remote verifier are not tested against a real private backup repository using an actual archive.
5. **No scheduler or retention.** No daily backup or cleanup is configured.
6. **Key custody.** Putting an unencrypted age private identity in the same private repository as ciphertext defeats cryptographic separation. Use separate custody for real learner data.
7. **No live app coordination.** A safe implementation must quiesce application writes or implement a coordinated, versioned in-process snapshot, including all non-SQLite state.

## Release gate

Before production deployment:
- Confirm actual Hobby profile layout from application source and a non-sensitive test deployment.
- Implement coordinated, complete profile snapshot in the app or a verified stopped-writer procedure.
- Run a genuine Tutor MCP learner API write, encrypted backup, isolated restore, and read-back.
- Upload a disposable encrypted fixture to a private GitHub repository, download it, verify and restore.
- Define key recovery, permissions, retention, alerting and rollback.
- Obtain explicit approval before switching Railway's production source, deploying, or interrupting service.

**Current status:** No real Railway backup exists. No production service change has been made.
