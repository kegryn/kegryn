package identity

import (
	"context"
	"log/slog"
	"time"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
)

func cleanup(ctx context.Context, q *sqlc.Queries) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			cutoff := sessions.Timestamp(now)
			_, sessionErr := q.DeleteExpiredUserSessions(
				ctx,
				sqlc.DeleteExpiredUserSessionsParams{Cutoff: cutoff},
			)
			_, flowErr := q.DeleteExpiredAuthFlows(ctx, sqlc.DeleteExpiredAuthFlowsParams{Cutoff: cutoff})
			if sessionErr != nil || flowErr != nil {
				slog.ErrorContext(ctx, "identity cleanup failed")
			}
		}
	}
}
