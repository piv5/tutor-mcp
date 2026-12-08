# Partial assessment migration and rollback

Status: experimental branch, not approved for production migration.

The fixed-reference BKT preview is a counterfactual, not a reconstruction of persisted learner state. In particular, placement starts with a different prior and can change other concepts; FSRS uses response times and skips certain observations; historical effective parameters and curriculum revisions matter. A successful preview must not authorize a database write.

## Migration protocol

1. Stop learner writes for the affected deployment and verify a restorable encrypted database backup. Record deployed commit, schema version, curriculum revisions and backup checksum.
2. Build an ordered, tenant-scoped evidence stream, including assessment versions, rubric totals, effective BKT parameters, response times, phase boundaries, adjudications, and placement effects. Reject missing or ambiguous evidence rather than inventing it.
3. Reconstruct the baseline under the original policy and compare it with persisted state for every affected concept, including FSRS fields and propagated estimates. Reject discrepancies; do not silently overwrite them.
4. Calculate the candidate state under the new version. Produce a read-only diff with the evidence watermark, policy versions, and all affected concept IDs.
5. Apply only an explicitly approved candidate under a transaction that revalidates the evidence watermark, curriculum version and current state. Preserve the original state and immutable evidence; never alter assessment scores or pass gates. Roll back the entire transaction on failure.
6. Verify state and routing before reopening writes. If rollback is needed before new evidence arrives, restore the previous state and policy together. If new evidence exists, replay it under the old policy instead of deleting it or blindly restoring a stale snapshot.

## Current blockers

- Full baseline replay of FSRS, phase transitions, graph propagation, and historical parameter changes is not implemented.
- Preview reads one concept with fixed reference parameters; it must continue returning migration_ready=false.
- No write endpoint or migration is enabled.
- New model calibration, integration tests, and CI must pass before deployment.
- Mixed assessment FSRS skip policy does not itself create an earlier review or a new memory card; evaluate routing for such cases separately.

No production data has been changed by this branch.
