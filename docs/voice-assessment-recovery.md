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

## Multi-item server protocol

1. Freeze the complete task and rubric with an ordered `item_ids` list in `prepare_assessment_attempt`. Use the returned `attempt_id` and `next_item_id`.
2. Call `submit_assessment_attempt` with that attempt ID, the current `item_id`, the exact response or its integrity hash, and an idempotency key. Advance only after `item_committed` is confirmed. An identical retry is safe. Changing a committed answer or submitting a later item early is rejected.
3. After reconnecting, call `prepare_pedagogical_turn` in context mode. Its `attempt.item_progress` contains the IDs, committed answers still available under retention, and the next item. Keep the original task and rubric.
4. When `ready_to_finalize` is true, call `submit_assessment_attempt` with `attempt_id`, `finalize_items: true`, and an idempotency key. The server submits the ordered saved responses as one attempt. Grade the frozen rubric through `record_interaction` as usual.

The server can confirm receipt of each item after persistence. Confirming that ChatGPT Voice sends these calls before asking the next question requires a separate client test.

## Checking a Voice session in the logs

Filter the service logs to `MCP tool completed` and the test interval. Use `request_id` for one call and `assessment_ref` to follow an attempt across calls and reconnects. The reference is a tenant-scoped pseudonym derived from the server-generated attempt ID. It appears on successful calls that return an attempt.

- `turn_mode` records `context` or `activity`. The `*_provided` and `conversation_transport_bound` flags distinguish explicit arguments, MCP conversation metadata and a transport binding. `finalize_items` records the submit option.
- `item_saved` reports a committed response and its one-based `item_number`. `next_item_number` identifies where to continue. `ready_to_finalize` confirms all items are saved.
- `item_already_committed` confirms the same answer was saved earlier. `idempotent_replay` serves a cached receipt and identifies its original action in `replayed_action`. Neither represents a new write. Item positions may be absent from receipts cached before diagnostics were added.
- `attempt_recovered` includes the pending attempt's status and, for multi-item assessments, the saved count and next position. `items_finalized`, `answer_submitted`, `attempt_evaluated` and `attempt_cancelled` report the corresponding transitions. `unbound_observation_saved` reports a learning observation without an assessment.
- `failure_code` reports a fixed reason such as `conversation_id_missing`, `pending_assessment`, `item_out_of_order` or `items_missing`. A failed call does not report a successful action.

The completion event excludes raw IDs, arguments, answers, content hashes, rubrics, scores, tokens and idempotency keys. These logs cover requests received by the server. Use the Voice session itself to check what the client said and when it spoke.

## Rollout
Implement and test on a separate branch from production feature/backup-export. Preserve production data and backups. Do not change the live learner model based on a reconstructed rubric or deploy untested changes.
