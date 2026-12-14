package billing

import (
	"net/http"

	"github.com/go-chi/chi/v5"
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
	overview      overview.Handler
	usageHandler  *usage.Handler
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
	reader := wallet.NewReader(db, funds)
	subs := subscriptions.NewService(db, client, catalog)
	return &Module{
		Wallet:        reader,
		overview:      overview.Handler{Entitlements: local, Subscriptions: subs, Wallet: reader},
		usageHandler:  usage.NewHandler(sqlc.New(db)),
		Automation:    automation.NewService(db, client, catalog, funds),
		Recovery:      recovery,
		client:        client,
		subscriptions: subscriptions.NewHandler(subs),
		Entitlements:  local,
		Usage:         usage.NewService(funds),
		checkout:      checkout.NewHandler(checkout.NewService(db, client, catalog)),
		webhooks:      webhooks.NewHandler(client, recovery),
	}
}

// RegisterRoutes applies membership checks to both API groups. Paddle
// authenticates webhook deliveries separately using its signature.
func RegisterRoutes(root, api chi.Router, m *Module, userAccess func(string) func(http.Handler) http.Handler) {
	webhooks.RegisterRoutes(root, m.webhooks)
	register := func(r chi.Router) {
		overview.RegisterRoutes(r, m.overview)
		plans.RegisterRoutes(r)
		entitlements.RegisterRoutes(r, m.Entitlements)
		wallet.RegisterRoutes(r, m.Wallet)
		usage.RegisterRoutes(r, m.usageHandler)
		subscriptions.RegisterRoutes(r, m.subscriptions)
		checkout.RegisterRoutes(r, m.checkout)
		automation.RegisterRoutes(r, m.Automation)
	}
	secured := api.With(userAccess("billing"))
	secured.Route("/billing", register)
	secured.Route("/organizations/{organization_id}/billing", func(r chi.Router) {
		register(r)
		subscriptions.RegisterLegacyRoutes(r, m.subscriptions)
		automation.RegisterLegacyRoutes(r, m.Automation)
	})
}
