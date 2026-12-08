# Real learning-event backup qualification (isolated hobby profile)

Status: NOT YET EXECUTED. This document is a test contract, not evidence of success.

## Isolation
- Use a disposable profile under /tmp, a separate test account and a distinct test curriculum.
- Never point test clients at the production URL or production volume.
- Do not use the production learner's credentials, data, or decryption key.

## Exercise and evidence
1. Initialize the disposable hobby profile and start the real Tutor MCP server.
2. Authenticate as the disposable learner using the supported hobby OAuth flow.
3. Call `init_domain` with a minimal test curriculum; retain the domain and concept IDs.
4. Call `start_learning_session`, then `prepare_pedagogical_turn(mode=activity)`.
5. Call `prepare_assessment_attempt` with a fixed test-only task and rubric.
6. Call `submit_assessment_attempt` with a synthetic answer.
7. Call `record_interaction` referencing the submitted attempt, valid rubric score and unique idempotency key.
8. Fetch `get_learner_state(view=progress)` and the available assessment/interaction audit readbacks. Save stable identifiers and expected state.
9. While the server is running, create the encrypted online snapshot. Verify the archive and restore it to a new disposable profile directory.
10. Start the same Tutor version against the restored directory, authenticate as the test learner and repeat readbacks.
11. Compare stable IDs, submitted response, assessment linkage, interaction count, concept mastery/evidence and review state. Fail on any missing or changed record.
12. Test an idempotent retry of the same interaction and assert no duplicate evidence.

## Negative cases
- Fail if an unrecognized profile file is present.
- Fail if the archive checksum is wrong, identity cannot decrypt, SQLite integrity fails, or the restored app is not ready.
- Fail if a restored response is present without its assessment linkage or if a duplicate interaction appears.

## Current guarantees and remaining limits
- A live-server SQLite snapshot with concurrent direct SQLite writes has passed on Railway.
- The complete MCP authenticated learning-write path has NOT been tested.
- A SQLite-consistent snapshot alone does not establish app-level atomicity across external side effects.
- No production backup, scheduled job, or production source change is authorized by this test contract.
