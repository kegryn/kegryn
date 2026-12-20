package billing

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/automation"
	"github.com/kegryn/kegryn/server/internal/billing/checkout"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/overview"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
	"github.com/kegryn/kegryn/server/internal/billing/usage"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/billing/webhooks"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
)

type Module struct {
	Wallet        *wallet.Reader
	Overview      overview.Handler
	UsageHandler  *usage.Handler
	Automation    *automation.Service
	Subscriptions *subscriptions.Handler
	Entitlements  *entitlements.Service
	Usage         *usage.Service
	Checkout      *checkout.Handler
	Webhooks      *webhooks.Handler
}

func New(db *pgxpool.Pool, client *paddle.Client, catalog *plans.Catalog) *Module {
	local := entitlements.NewService(db)
	funds := wallet.NewService(local)
	events := webhooks.NewService(db, catalog, client)
	reader := wallet.NewReader(db, funds)
	subs := subscriptions.NewService(db, client, catalog)
	return &Module{
		Wallet: reader,
		Overview: overview.Handler{
			Entitlements:  local,
			Subscriptions: subs,
			Wallet:        reader,
		},
		UsageHandler:  usage.NewHandler(sqlc.New(db)),
		Automation:    automation.NewService(db, client, catalog, funds),
		Subscriptions: subscriptions.NewHandler(subs),
		Entitlements:  local,
		Usage:         usage.NewService(funds),
		Checkout:      checkout.NewHandler(checkout.NewService(db, client, catalog)),
		Webhooks:      webhooks.NewHandler(events),
	}
}
