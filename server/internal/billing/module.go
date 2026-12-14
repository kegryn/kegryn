package billing

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/automation"
	"github.com/kegryn/kegryn/server/internal/billing/checkout"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
	"github.com/kegryn/kegryn/server/internal/billing/usage"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/billing/webhooks"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
)

type Module struct {
	queries       *sqlc.Queries
	Automation    *automation.Service
	Recovery      *webhooks.Service
	client        *paddle.Client
	subscriptions *subscriptions.Handler
	Entitlements  *entitlements.Service
	Usage         *usage.Service
	checkout      *checkout.Handler
	webhooks      *webhooks.Handler
}

func New(db *pgxpool.Pool, client *paddle.Client, catalog *plans.Catalog) *Module {
	local := entitlements.NewService(db)
	funds := wallet.NewService(local)
	recovery := webhooks.NewService(db, catalog)
	return &Module{
		queries:       sqlc.New(db),
		Automation:    automation.NewService(db, client, catalog, funds),
		Recovery:      recovery,
		client:        client,
		subscriptions: subscriptions.NewHandler(subscriptions.NewService(db, client, catalog)),
		Entitlements:  local,
		Usage:         usage.NewService(funds),
		checkout:      checkout.NewHandler(checkout.NewService(db, client, catalog)),
		webhooks:      webhooks.NewHandler(client, recovery),
	}
}
