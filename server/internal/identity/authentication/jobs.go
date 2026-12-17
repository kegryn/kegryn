package authentication

import (
	"context"
	"log/slog"
	"time"

	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
)

func (s Service) RunCleanup(ctx context.Context) {
	q := sqlc.New(s.DB)
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			cutoff := sessions.Timestamp(now)
			_, codeErr := q.DeleteExpiredAuthExchangeCodes(
				ctx,
				sqlc.DeleteExpiredAuthExchangeCodesParams{Cutoff: cutoff},
			)
			_, flowErr := q.DeleteExpiredAuthFlows(ctx, sqlc.DeleteExpiredAuthFlowsParams{Cutoff: cutoff})
			if codeErr != nil || flowErr != nil {
				slog.ErrorContext(ctx, "authentication cleanup failed")
			}
		}
	}
}
