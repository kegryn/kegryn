package sessions

import (
	"context"
	"log/slog"
	"time"

	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func (s Service) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	// Sweep immediately so restarts do not delay cleanup.
	for now := time.Now(); ctx.Err() == nil; {
		cutoff := pgconv.TimeToTimestamptz(now)
		_, sessionErr := s.Q.DeleteExpiredUserSessions(
			ctx,
			sqlc.DeleteExpiredUserSessionsParams{Cutoff: cutoff},
		)
		if sessionErr != nil {
			slog.ErrorContext(ctx, "session cleanup failed")
		}
		select {
		case <-ctx.Done():
			return
		case now = <-ticker.C:
		}
	}
}
