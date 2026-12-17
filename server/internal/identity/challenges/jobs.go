package challenges

import (
	"context"
	"log/slog"
	"time"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
)

func RunCleanup(ctx context.Context, q *sqlc.Queries) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			cutoff := sessions.Timestamp(now)
			// Keep the purpose of an outstanding challenge available for resend.
			// Flow expiration cascades to any remaining challenge records.
			_, err := q.DeleteExpiredAuthChallenges(ctx, sqlc.DeleteExpiredAuthChallengesParams{Cutoff: cutoff})
			if err != nil {
				slog.ErrorContext(ctx, "challenge cleanup failed")
			}
		}
	}
}
