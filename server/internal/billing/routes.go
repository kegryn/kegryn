package billing

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/billing/accounts"
)

// RegisterRoutes keeps signed Paddle deliveries outside browser authentication.
func RegisterRoutes(root, api chi.Router, m *Module, userAccess func(string) func(http.Handler) http.Handler) {
	root.Post("/v1/webhooks/paddle", m.webhooks.ServeHTTP)
	scoped := accounts.WithOrganization
	register := func(r chi.Router) {
		r.Get("/", scoped(m.overview))
		r.Get("/plans", scoped(listPlans))
		r.Get("/entitlements", scoped(m.Entitlements.Get))
		r.Get("/wallet", scoped(m.Automation.Wallet))
		r.Get("/usage", scoped(history("usage", m.queries.ListBillingUsage)))
		r.Get("/ledger", scoped(history("ledger", m.queries.ListBillingLedger)))
		r.Get("/subscription", scoped(m.subscription))

		r.Post("/checkout", scoped(m.checkout.Checkout))
		r.Post("/top-up", scoped(m.checkout.TopUp))
		r.Post("/portal", scoped(m.subscriptions.Portal))
		r.Post("/subscription/change", scoped(m.subscriptions.ChangePlan))
		r.Post("/subscription/cancel", scoped(m.subscriptions.Cancel))
		r.Put("/auto-recharge", scoped(m.Automation.Wallet))
	}
	secured := api.With(userAccess("billing"))
	secured.Route("/billing", register)
	secured.Route("/organizations/{organization_id}/billing", func(r chi.Router) {
		register(r)
		r.Put("/wallet", scoped(m.Automation.Wallet))
		r.Post("/subscription", scoped(m.subscriptions.Change))
	})
}
