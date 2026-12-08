# Railway Hobby backup implementation specification

Status: implementation design, NOT deployed. Production remains on upstream main.

## Why the existing scripts cannot simply run on Railway
The production Dockerfile uses a `scratch` final image with only the Tutor MCP binary, CA certificates and notices. There is no shell, tar, age, Python or curl in the running image. The existing `scripts/backup-hobby-*.sh` therefore cannot be invoked in production even if a terminal were available. GitHub Actions cannot see /data/hobby; Railway fork_exec is not production exec.

## Proposed architecture
Implement an **opt-in in-process Go backup job** in the existing Tutor MCP binary, behind an explicit environment feature flag, never as an unauthenticated public HTTP endpoint.

1. Application owns a backup mutex and temporarily blocks new writes to all persistent profile resources while taking a consistent snapshot. Inventory all resources under /data/hobby, including SQLite, keys.json, narrative files and any auxiliary state. Confirm interactions with background jobs and key rotation.
2. Use SQLite's supported online backup mechanism (or VACUUM INTO with suitable coordination) to snapshot SQLite, not raw-copy a live WAL database.
3. Include the other profile files in the same logical snapshot. If an atomic cross-resource snapshot is impossible, use a short write-quiesce window and document that invariant.
4. Stream a tar archive through age-compatible encryption directly to a temporary file or remote sink, avoiding plaintext archives. Use a configured public recipient. The age private identity must never be supplied to the production service.
5. Upload encrypted bytes over HTTPS to an off-Railway destination with a least-privilege credential. Do not log secrets or archive contents. Fail closed on HTTP errors, partial upload, or checksum mismatch.
6. Verify remote object exists and matches checksum; write a small status marker (timestamp, checksum, size, version) without secrets.
7. Provide a manual one-shot trigger that is authenticated and operator-only (or a strictly internal scheduled job), with rate limiting, no client access to the resulting archive and no arbitrary filesystem path input.
8. Test full restore in a disposable environment using the same binary version, and read actual authenticated learner evidence. Do not consider /ready alone sufficient.
9. Add a backup schedule and missed-backup alert only after a successful manual run.

## Security and cost constraints
- Production source currently points to ArnaudGuiovanna/tutor-mcp main. Changes in piv5/tutor-mcp/feature/backup-export do nothing until the source/deployment is explicitly changed.
- GitHub repository contents API has practical file size and request limits; verify backup size and upload path before choosing it. For larger archives use another off-site store.
- The pilot plan to put both encrypted archive and age private key in one private GitHub repo does NOT provide meaningful separation of secrets. Recommend private key offline or in a distinct secret store before production backup.
- Never store the GitHub upload token in the public repository or print it in CI.
- Preserve a rollback deployment and do not touch the production volume or keys.json during feature development.

## Acceptance criteria
- New automated tests demonstrate concurrent writes, all-profile-resource inclusion, encryption, upload failure behavior and independent restore.
- An authenticated learner record survives backup and restore, and remains accessible through the Tutor application.
- Operator reviews the exact production config/source change and explicitly approves rollout.
- First encrypted archive is verified at the off-site destination, with a successful isolated restore, before marking the system protected.
