package identity

import (
	"context"

	"github.com/kegryn/kegryn/server/internal/identity/credentials"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/authentication"
	"github.com/kegryn/kegryn/server/internal/identity/challenges"
	"github.com/kegryn/kegryn/server/internal/identity/session"
	"github.com/kegryn/kegryn/server/internal/identity/users"
	"github.com/kegryn/kegryn/server/internal/integrations/reloop"
	"github.com/kegryn/kegryn/server/internal/platform/config"
	"github.com/ulule/limiter/v3"
)

type Module struct {
	Credentials    *credentials.Handler
	Auth           *authentication.Handler
	Profile        *users.Handler
	Sessions       session.Service
	SessionHandler *session.Handler
}

func New(ctx context.Context, pool *pgxpool.Pool, c config.Config, store limiter.Store) (*Module, error) {
	keys, err := challenges.NewKeys(c.AuthHMACKeys)
	if err != nil {
		return nil, err
	}
	mail, err := reloop.NewClient(c.ReloopKey, c.ReloopFrom)
	if err != nil {
		return nil, err
	}

	module := newModule(pool, c.FrontendURL, keys, mail, store)
	go module.Sessions.RunCleanup(ctx)
	return module, nil
}

func newModule(
	pool *pgxpool.Pool,
	origin string,
	keys challenges.Keys,
	mail authentication.Mailer,
	store limiter.Store,
) *Module {
	repo := session.Repository{DB: pool}
	sessionService := session.Service{Q: sqlc.New(pool), Repository: repo}
	return &Module{
		Credentials: &credentials.Handler{Service: credentials.Service{Repository: repo, Store: store}},
		Auth: &authentication.Handler{
			Origin: origin,
			Service: authentication.Service{
				DB:       pool,
				Keys:     keys,
				Redirect: origin + "/verify",
				Mail:     mail,
				Store:    store,
			},
		},
		Profile:        &users.Handler{Service: users.Service{Repository: repo}},
		Sessions:       sessionService,
		SessionHandler: &session.Handler{Service: sessionService},
	}
}
