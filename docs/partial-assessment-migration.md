# Partial assessment migration and rollback

The fixed-reference BKT comparison estimates the effect of scoring changes for one concept. The course Replay preview reconstructs BKT, FSRS, and Adaptive Placement using the active policies and the recorded course history. Only the course preview supplies a plan digest for the operator command.

## Recalculate an eligible course

1. Verify a restorable database backup and record the application and schema versions.
2. Generate a read-only course preview and review the model changes. Replay requires a course created after the phase-journal migration, retained observations, and consistent historical curriculum and assessment records. The command rejects incomplete histories.
3. Apply the reviewed plan using its digest. The transaction revalidates the evidence and current model values, saves the previous values, and writes the new estimates. It preserves original answers, grades, and assessment gates.
4. Verify the resulting model using a fresh preview. The last apply can be rolled back with its digest while the checkpoint is current. New evidence or edits to the affected model rows can invalidate the checkpoint.

The command and database role setup are documented in [Course model replay](../OPERATIONS.md#course-model-replay).

## Plan a production policy change

Record the current and target policy versions and verify the effect on representative courses before approving a production migration. Courses with incomplete history require a separate migration strategy. Keep the previous application build and a restorable backup available for recovery beyond the last replay checkpoint.
