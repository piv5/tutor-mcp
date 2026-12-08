# Railway backup rollout checklist

## Current verified status

- Disposable local backup smoke test: GitHub Actions run 48106206023 passed.
- Safety negative tests: GitHub Actions run 48106378215 passed.
- These tests do not prove a production backup exists or can be restored.

## Production deployment constraints

- Railway production uses the upstream repository and `/data/hobby` on a persistent volume.
- Connected Railway management tools do not expose an interactive shell for the live service or a free volume snapshot operation.
- Existing offline backup script requires all writers to be stopped. It cannot safely run as a background task while the Tutor MCP server writes SQLite.
- A GitHub Actions runner cannot directly mount the Railway volume.

## Safe next steps (no production changes yet)

1. Identify the exact Hobby database and keys layout from source at the deployed commit, and decide whether an online SQLite backup API can snapshot it without violating application consistency.
2. Implement a narrowly scoped internal backup command/job with no unauthenticated public endpoint. Keep secrets out of logs.
3. Run a real application restore test using disposable Tutor MCP data, not only a synthetic SQLite database.
4. Provision age encryption keys and a least-privilege GitHub upload token; document that keeping private key and ciphertext in the same private repository is pilot-only and does not defend against compromise of that repository.
5. Verify the deployment rollback path and keep the original service running until the new backup path is tested in an isolated Railway environment.
6. Only after explicit production rollout approval, deploy the backup job and confirm one complete offsite archive plus a successful isolated restore.
7. Then enable daily scheduling and alerting on failed backups.

## Important operational caveats

- Never put a plaintext database or keys.json in a Git commit, CI artifact, or log.
- Never copy only an open SQLite main file. For offline copy, stop all writers and preserve WAL/SHM and original keys.json.
- GitHub repository access is effectively decryption access if the private age identity is stored beside the encrypted archives.
- A successful CI test is not a successful production backup.
