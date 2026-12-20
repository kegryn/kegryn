package challenges

import (
	"context"
	"log/slog"
	"time"

	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func RunCleanup(ctx context.Context, q *sqlc.Queries) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	// Sweep immediately so restarts do not delay cleanup.
	for now := time.Now(); ctx.Err() == nil; {
		cutoff := pgconv.TimeToTimestamptz(now)
		// Keep the purpose of an outstanding challenge available for resend.
		// Flow expiration cascades to any remaining challenge records.
		_, err := q.DeleteExpiredAuthChallenges(ctx, sqlc.DeleteExpiredAuthChallengesParams{Cutoff: cutoff})
		if err != nil {
			slog.ErrorContext(ctx, "challenge cleanup failed")
		}
		select {
		case <-ctx.Done():
			return
		case now = <-ticker.C:
		}
	}
}
