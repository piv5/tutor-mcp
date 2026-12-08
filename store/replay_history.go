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
	ListReplayInteractions(ctx context.Context, learnerID, domainID, concept string, afterTime time.Time, afterID int64, limit int) ([]*models.Interaction, error)
	ListReplaySnapshots(ctx context.Context, learnerID, domainID, concept string, afterTime time.Time, afterID int64, limit int) ([]*models.PedagogicalSnapshot, error)
}
