package identity

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/authentication"
	"github.com/kegryn/kegryn/server/internal/identity/challenges"
	"github.com/kegryn/kegryn/server/internal/identity/credentials"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/identity/users"
	"github.com/kegryn/kegryn/server/internal/integrations/reloop"
	"github.com/kegryn/kegryn/server/internal/notifications/alerts"
	"github.com/kegryn/kegryn/server/internal/platform/config"
	"github.com/ulule/limiter/v3"
)

type Module struct {
	Credentials *credentials.Handler
	Auth        *authentication.Handler
	Profile     *users.Handler
	Sessions    *sessions.Handler
}

func New(ctx context.Context, pool *pgxpool.Pool, c config.Config, store limiter.Store, notices *alerts.Service) (*Module, error) {
	keys, err := challenges.NewKeys(c.AuthHMACKeys)
	if err != nil {
		return nil, err
	}
	mail, err := reloop.NewClient(c.ReloopKey, c.ReloopFrom)
	if err != nil {
		return nil, err
	}

	module := newModule(pool, c.FrontendURL, keys, mail, store)
	module.Auth.Service.Alerts = notices
	module.Credentials.Service.Alerts = notices
	go module.Sessions.Service.RunCleanup(ctx)
	go module.Auth.Service.RunCleanup(ctx)
	go challenges.RunCleanup(ctx, sqlc.New(pool))
	return module, nil
}

func newModule(
	pool *pgxpool.Pool,
	origin string,
	keys challenges.Keys,
	mail challenges.Mailer,
	store limiter.Store,
) *Module {
	repo := sessions.Repository{DB: pool}
	sessionService := sessions.Service{Q: sqlc.New(pool), Repository: repo}
	credentialService := credentials.Service{Repository: repo, Store: store}

	auth := &authentication.Handler{
		Origin: origin,
		Service: authentication.Service{
			DB:        pool,
			Keys:      keys,
			Publisher: challenges.Publisher{Mail: mail},
			Store:     store,
		},
	}
	return &Module{
		Auth:        auth,
		Credentials: &credentials.Handler{Service: credentialService},
		Profile:     &users.Handler{Service: users.Service{Repository: repo}},
		Sessions:    &sessions.Handler{Service: sessionService},
	}
}
