package session

import (
	"context"
	"log/slog"
	"time"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
)

func (s Service) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			cutoff := Timestamp(now)
			_, sessionErr := s.Q.DeleteExpiredUserSessions(
				ctx,
				sqlc.DeleteExpiredUserSessionsParams{Cutoff: cutoff},
			)
			_, flowErr := s.Q.DeleteExpiredAuthFlows(ctx, sqlc.DeleteExpiredAuthFlowsParams{Cutoff: cutoff})
			if sessionErr != nil || flowErr != nil {
				slog.ErrorContext(ctx, "identity cleanup failed")
			}
		}
	}
}
