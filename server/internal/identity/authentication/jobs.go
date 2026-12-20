package authentication

import (
	"context"
	"log/slog"
	"time"

	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func (s Service) RunCleanup(ctx context.Context) {
	q := sqlc.New(s.DB)
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	// Sweep immediately so restarts do not delay cleanup.
	for now := time.Now(); ctx.Err() == nil; {
		cutoff := pgconv.TimeToTimestamptz(now)
		_, flowErr := q.DeleteExpiredAuthFlows(ctx, sqlc.DeleteExpiredAuthFlowsParams{Cutoff: cutoff})
		if flowErr != nil {
			slog.ErrorContext(ctx, "authentication cleanup failed")
		}
		select {
		case <-ctx.Done():
			return
		case now = <-ticker.C:
		}
	}
}
