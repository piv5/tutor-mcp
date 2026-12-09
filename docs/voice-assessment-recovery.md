# Durable assessment recovery for ChatGPT voice

## Verified incident, 2026-12-08 (UTC)
Production Railway logs show successful prepare_pedagogical_turn at 20:16:05 and prepare_assessment_attempt at 20:16:14. In the inspected 20:15–20:30 interval there are no submit_assessment_attempt or record_interaction calls. The session remains open with last_active_at 20:16:14 and no recent observations. A separate get_conversation_context call failed because conversation_id is required. The absence of writes is confirmed; a voice transport defect is not established. Do not reconstruct a frozen rubric after seeing answers.

## Proposed protocol
1. Add authenticated pending-attempt lookup scoped to learner, domain and session, returning attempt ID, immutable task/rubric, status and committed response state. Return ambiguity explicitly; never select an unrelated attempt.
2. Include outstanding attempts in read-only pedagogical context; activity routing must offer resume/resolve rather than silently advance past outstanding responses. Support authorized explicit domain/session fallback for unbound clients.
3. For multi-item assessments, persist each item response with stable item ID and idempotency key before presenting the next item. Finalize only against the original frozen rubric. Keep atomic evaluation and existing compatibility.
4. Record modality, visibility and unknown timing; distinguish retrospective observations from verified assessment evidence.
5. Client must acknowledge storage only after server confirmation. Retry exact requests using the same idempotency key. Server cannot guarantee recording of speech that never reaches it.

## Acceptance tests
- Prepare, reconnect without conversation_id, recover original attempt, submit and evaluate exactly once.
- Interrupt after each stage, retry without loss or double model update.
- Interrupt multi-item assessment after item 2; resume at item 3 with original rubric and responses.
- Verify cross-learner and cross-domain isolation, ambiguity, cancelled and expired attempts.
- Ensure next activity cannot silently bypass unresolved attempt and mere preparation does not advance mastery.
- End-to-end voice and text smoke tests on isolated test environment; verify receipts and learner model before production rollout.

## Verified with the HTTP MCP client

`TestStreamableHTTPClientCompletesTutoringLoop` opens a new connection after preparing the assessment, after submitting the response, and before retrying grading. It checks recovery of the original task and rubric, refuses to advance while the attempt is pending, and verifies that the retry creates only one graded observation. The test exercises the server contract for an unbound client. Per-item capture and the ChatGPT voice transport need their own end-to-end checks.

## Rollout
Implement and test on a separate branch from production feature/backup-export. Preserve production data and backups. Do not change the live learner model based on a reconstructed rubric or deploy untested changes.
