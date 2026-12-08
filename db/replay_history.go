package db

import (
	"context"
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

// ListReplayInteractions reads only current, applicable interactions.
func (s *Store) ListReplayInteractions(ctx context.Context, learnerID, domainID, concept string, afterTime time.Time, afterID int64, limit int) ([]*models.Interaction, error) {
	if err := validateReplayPage(learnerID, domainID, concept, afterTime, afterID, limit); err != nil {
		return nil, err
	}
	query := `SELECT ` + interactionCols + ` FROM ` + currentInteractionsSQL + ` AS interactions
	 WHERE learner_id = ? AND domain_id = ? AND concept = ?`
	args := []any{learnerID, domainID, concept}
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
func (s *Store) ListReplaySnapshots(ctx context.Context, learnerID, domainID, concept string, afterTime time.Time, afterID int64, limit int) ([]*models.PedagogicalSnapshot, error) {
	if err := validateReplayPage(learnerID, domainID, concept, afterTime, afterID, limit); err != nil {
		return nil, err
	}
	query := `SELECT ` + pedagogicalSnapshotCols + `,
	 COALESCE((SELECT i.curriculum_invalidated_version FROM interactions i
	 WHERE i.id = pedagogical_snapshots.interaction_id AND i.learner_id = pedagogical_snapshots.learner_id), -1)
	 FROM pedagogical_snapshots WHERE learner_id = ? AND domain_id = ? AND concept = ?`
	args := []any{learnerID, domainID, concept}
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
