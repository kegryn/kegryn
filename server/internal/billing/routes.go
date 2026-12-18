package billing

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/billing/automation"
	"github.com/kegryn/kegryn/server/internal/billing/checkout"
	"github.com/kegryn/kegryn/server/internal/billing/entitlements"
	"github.com/kegryn/kegryn/server/internal/billing/overview"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
	"github.com/kegryn/kegryn/server/internal/billing/subscriptions"
	"github.com/kegryn/kegryn/server/internal/billing/usage"
	"github.com/kegryn/kegryn/server/internal/billing/wallet"
	"github.com/kegryn/kegryn/server/internal/billing/webhooks"
)

func RegisterRoutes(
	root, api chi.Router,
	m *Module,
	userAccess func(string) func(http.Handler) http.Handler,
) {
	webhooks.RegisterRoutes(root, m.webhooks)
	api.With(userAccess("billing")).Route("/billing", func(r chi.Router) {
		overview.RegisterRoutes(r, m.overview)
		plans.RegisterRoutes(r)
		entitlements.RegisterRoutes(r, m.Entitlements)
		wallet.RegisterRoutes(r, m.Wallet)
		usage.RegisterRoutes(r, m.usageHandler)
		subscriptions.RegisterRoutes(r, m.subscriptions)
		checkout.RegisterRoutes(r, m.checkout)
		automation.RegisterRoutes(r, m.Automation)
	})
}
