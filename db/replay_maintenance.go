package db

import (
	"context"
	"database/sql"
	"fmt"

	"tutor-mcp/models"
	"tutor-mcp/store"
)

// WithCourseReplay serializes maintenance against runtime writes. PostgreSQL
// maintenance uses NOWAIT so an active writer causes a retryable failure.
func (s *Store) WithCourseReplay(ctx context.Context, scope models.TenantScope, domain string, fn func(context.Context, store.Store, string) (string, error)) error {
	return s.WithTenantTx(ctx, scope, func(ctx context.Context, port store.Store) error {
		tx := port.(*Store)
		if tx.dialect == DialectPostgres {
			if _, err := tx.exec(ctx, `LOCK TABLE domains, interactions, concept_states, assessment_attempts, assessment_reviews, assessment_adjudications, pedagogical_snapshots, calibration_records, curriculum_versions, domain_phase_history IN SHARE ROW EXCLUSIVE MODE NOWAIT`); err != nil {
				return err
			}
		}
		var coverage sql.NullInt64
		var checkpoint sql.NullString
		if err := tx.queryRow(ctx, `SELECT replay_coverage,replay_checkpoint FROM domains WHERE id=? AND tenant_id=? AND learner_id=? AND deleted_at IS NULL`, domain, scope.TenantID, scope.LearnerID).Scan(&coverage, &checkpoint); err != nil {
			return err
		}
		if !coverage.Valid || coverage.Int64 != 1 {
			return fmt.Errorf("complete observation retention from course creation is required")
		}
		next, err := fn(ctx, port, checkpoint.String)
		if err != nil || next == checkpoint.String {
			return err
		}
		_, err = tx.exec(ctx, `UPDATE domains SET replay_checkpoint=? WHERE id=? AND learner_id=? AND tenant_id=?`, next, domain, scope.LearnerID, scope.TenantID)
		return err
	})
}
