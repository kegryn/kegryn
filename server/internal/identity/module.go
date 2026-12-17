package identity

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/authentication"
	"github.com/kegryn/kegryn/server/internal/identity/challenges"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/integrations/reloop"
	"github.com/kegryn/kegryn/server/internal/platform/config"
	"github.com/ulule/limiter/v3"
)

type Module struct {
	Auth     authentication.Handler
	Sessions sessions.Service
}

func New(ctx context.Context, pool *pgxpool.Pool, c config.Config, store limiter.Store) (*Module, error) {
	keys, e := challenges.NewKeys(c.AuthHMACKeys)
	if e != nil {
		return nil, e
	}
	mail, e := reloop.NewClient(c.ReloopKey, c.ReloopFrom)
	if e != nil {
		return nil, e
	}
	q := sqlc.New(pool)
	m := &Module{Sessions: sessions.Service{Q: q}, Auth: authentication.Handler{DB: pool, Mail: mail, Store: store, Origin: c.FrontendURL, Service: authentication.Service{Keys: keys, Redirect: c.FrontendURL + "/verify"}}}
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				cutoff := sessions.Timestamp(now)
				_, e1 := q.DeleteExpiredUserSessions(ctx, sqlc.DeleteExpiredUserSessionsParams{Cutoff: cutoff})
				_, e2 := q.DeleteExpiredAuthFlows(ctx, sqlc.DeleteExpiredAuthFlowsParams{Cutoff: cutoff})
				if e1 != nil || e2 != nil {
					slog.ErrorContext(ctx, "identity cleanup failed")
				}
			}
		}
	}()
	return m, nil
}
