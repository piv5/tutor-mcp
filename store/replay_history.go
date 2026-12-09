package store

import (
	"context"
	"time"

	"tutor-mcp/models"
)

// ReplayHistoryReader is the paginated, scoped history port for offline replay.
// A zero cursor denotes the beginning. Every page is in ascending (time, ID)
// order, and a nonzero cursor is exclusive. A page is limited to 500 rows.
type ReplayHistoryReader interface {
	ListReplayInteractions(ctx context.Context, scope models.TenantScope, domainID, concept string, afterTime time.Time, afterID int64, limit int) ([]*models.Interaction, error)
	ListReplaySnapshots(ctx context.Context, scope models.TenantScope, domainID, concept string, afterTime time.Time, afterID int64, limit int) ([]*models.PedagogicalSnapshot, error)
}

type ReplayPhaseEntry struct {
	At           time.Time
	Phase        models.Phase
	GraphVersion int
}
type ReplayPhaseReader interface {
	ReplayObservationCount(context.Context, models.TenantScope, string) (int, error)
	ListReplayPhases(context.Context, models.TenantScope, string) ([]ReplayPhaseEntry, error)
}
