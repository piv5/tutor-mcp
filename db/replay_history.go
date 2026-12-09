package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"tutor-mcp/models"
	storeport "tutor-mcp/store"
)

var _ storeport.ReplayHistoryReader = (*Store)(nil)

func validateReplayPage(learnerID, domainID, concept string, afterTime time.Time, afterID int64, limit int) error {
	if learnerID == "" || domainID == "" || concept == "" || limit < 1 || limit > 500 || afterID < 0 || afterTime.IsZero() != (afterID == 0) {
		return fmt.Errorf("invalid replay page scope, cursor or size")
	}
	return nil
}

// ListReplayInteractions includes observations subsequently invalidated by curriculum revisions.
func (s *Store) ListReplayInteractions(ctx context.Context, scope models.TenantScope, domainID, concept string, afterTime time.Time, afterID int64, limit int) ([]*models.Interaction, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if err := validateReplayPage(scope.LearnerID, domainID, concept, afterTime, afterID, limit); err != nil {
		return nil, err
	}
	query := `SELECT ` + interactionCols + ` FROM interactions
	 WHERE tenant_id = ? AND learner_id = ? AND domain_id = ? AND concept = ?`
	args := []any{scope.TenantID, scope.LearnerID, domainID, concept}
	if afterID != 0 {
		query += ` AND (created_at > ? OR (created_at = ? AND id > ?))`
		args = append(args, afterTime, afterTime, afterID)
	}
	query += ` ORDER BY created_at ASC, id ASC LIMIT ?`
	rows, err := s.query(ctx, query, append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("read replay interactions: %w", err)
	}
	defer rows.Close()
	return scanInteractions(rows)
}

// ListReplaySnapshots uses the snapshot primary key as tie breaker so even
// duplicate snapshots for one interaction are returned and can be rejected.
func (s *Store) ListReplaySnapshots(ctx context.Context, scope models.TenantScope, domainID, concept string, afterTime time.Time, afterID int64, limit int) ([]*models.PedagogicalSnapshot, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if err := validateReplayPage(scope.LearnerID, domainID, concept, afterTime, afterID, limit); err != nil {
		return nil, err
	}
	query := `SELECT ` + pedagogicalSnapshotCols + `,
	 COALESCE((SELECT i.curriculum_invalidated_version FROM interactions i
	 WHERE i.id = pedagogical_snapshots.interaction_id AND i.learner_id = pedagogical_snapshots.learner_id), -1)
	 FROM pedagogical_snapshots WHERE tenant_id = ? AND learner_id = ? AND domain_id = ? AND concept = ?`
	args := []any{scope.TenantID, scope.LearnerID, domainID, concept}
	if afterID != 0 {
		query += ` AND (created_at > ? OR (created_at = ? AND id > ?))`
		args = append(args, afterTime, afterTime, afterID)
	}
	query += ` ORDER BY created_at ASC, id ASC LIMIT ?`
	rows, err := s.query(ctx, query, append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("read replay snapshots: %w", err)
	}
	defer rows.Close()
	return scanPedagogicalSnapshots(rows)
}

func (s *Store) ListReplayPhases(ctx context.Context, scope models.TenantScope, domainID string) ([]storeport.ReplayPhaseEntry, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	rows, err := s.query(ctx, `SELECT changed_at, phase, graph_version FROM domain_phase_history WHERE tenant_id=? AND learner_id=? AND domain_id=? ORDER BY id`, scope.TenantID, scope.LearnerID, domainID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []storeport.ReplayPhaseEntry
	for rows.Next() {
		var entry storeport.ReplayPhaseEntry
		var at flexTime
		if err := rows.Scan(&at, &entry.Phase, &entry.GraphVersion); err != nil {
			return nil, err
		}
		entry.At = at.Time.UTC()
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Store) ReplayObservationCount(ctx context.Context, scope models.TenantScope, domain string) (int, error) {
	if err := scope.Validate(); err != nil {
		return 0, err
	}
	var count int
	err := s.queryRow(ctx, `SELECT (SELECT COUNT(*) FROM interactions i WHERE i.learner_id=d.learner_id AND i.tenant_id=d.tenant_id AND i.domain_id=d.id)
 FROM domains d WHERE d.id=? AND d.tenant_id=? AND d.learner_id=? AND d.replay_coverage=1`, domain, scope.TenantID, scope.LearnerID).Scan(&count)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("complete observation retention from course creation is required")
	}
	return count, err
}
