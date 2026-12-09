package db

import (
	"context"
	"testing"
	"time"

	"tutor-mcp/models"
)

func TestReplayHistoryPagination(t *testing.T) {
	s := setupTestDB(t)
	ctx := context.Background()
	at := time.Now().UTC().Truncate(time.Second)
	const count = 501
	for i := 0; i < count; i++ {
		row := &models.Interaction{
			LearnerID:    "L1",
			DomainID:     "domain-1",
			Concept:      "fractions",
			ActivityType: string(models.ActivityPractice),
			Success:      true,
			CreatedAt:    at,
		}
		if err := s.CreateInteraction(ctx, row); err != nil {
			t.Fatal(err)
		}
		snapshot := &models.PedagogicalSnapshot{
			InteractionID:   row.ID,
			LearnerID:       row.LearnerID,
			DomainID:        row.DomainID,
			Concept:         row.Concept,
			ActivityType:    row.ActivityType,
			BeforeJSON:      "{}",
			ObservationJSON: "{}",
			AfterJSON:       "{}",
			DecisionJSON:    "{}",
			CreatedAt:       at,
		}
		if err := s.CreatePedagogicalSnapshot(ctx, snapshot); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.ListReplayInteractions(ctx, models.LegacyPrincipal("L1").TenantScope(), "domain-1", "fractions", time.Time{}, 0, 500)
	if err != nil || len(rows) != 500 {
		t.Fatalf("first interactions page: count=%d err=%v", len(rows), err)
	}
	last := rows[len(rows)-1]
	tail, err := s.ListReplayInteractions(ctx, models.LegacyPrincipal("L1").TenantScope(), "domain-1", "fractions", last.CreatedAt, last.ID, 500)
	if err != nil || len(tail) != 1 || tail[0].ID <= last.ID {
		t.Fatalf("second interactions page: count=%d err=%v", len(tail), err)
	}
	snapshots, err := s.ListReplaySnapshots(ctx, models.LegacyPrincipal("L1").TenantScope(), "domain-1", "fractions", time.Time{}, 0, 500)
	if err != nil || len(snapshots) != 500 {
		t.Fatalf("first snapshots page: count=%d err=%v", len(snapshots), err)
	}
	end := snapshots[len(snapshots)-1]
	rest, err := s.ListReplaySnapshots(ctx, models.LegacyPrincipal("L1").TenantScope(), "domain-1", "fractions", end.CreatedAt, end.ID, 500)
	if err != nil || len(rest) != 1 || rest[0].ID <= end.ID {
		t.Fatalf("second snapshots page: count=%d err=%v", len(rest), err)
	}
	if rest[0].InteractionID != tail[0].ID {
		t.Fatal("snapshot and interaction pages do not match")
	}
	empty, err := s.ListReplayInteractions(ctx, models.LegacyPrincipal("L1").TenantScope(), "domain-1", "fractions", tail[0].CreatedAt, tail[0].ID, 500)
	if err != nil || len(empty) != 0 {
		t.Fatalf("terminal page: count=%d err=%v", len(empty), err)
	}
	other, err := s.ListReplaySnapshots(ctx, models.LegacyPrincipal("L1").TenantScope(), "domain-1", "other", time.Time{}, 0, 500)
	if err != nil || len(other) != 0 {
		t.Fatalf("unrelated concept: count=%d err=%v", len(other), err)
	}
	if _, err := s.ListReplayInteractions(ctx, models.LegacyPrincipal("L1").TenantScope(), "domain-1", "fractions", at, 0, 500); err == nil {
		t.Fatal("inconsistent cursor must be rejected")
	}
}
