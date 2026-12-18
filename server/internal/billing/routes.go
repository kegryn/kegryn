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
	root chi.Router,
	router chi.Router,
	module *Module,
	userAccess func(string) func(http.Handler) http.Handler,
) {
	webhooks.RegisterRoutes(root, module.Webhooks)

	router = router.With(userAccess("billing"))

	overview.RegisterRoutes(router, module.Overview)
	plans.RegisterRoutes(router)
	entitlements.RegisterRoutes(router, module.Entitlements)
	wallet.RegisterRoutes(router, module.Wallet)
	usage.RegisterRoutes(router, module.UsageHandler)
	subscriptions.RegisterRoutes(router, module.Subscriptions)
	checkout.RegisterRoutes(router, module.Checkout)
	automation.RegisterRoutes(router, module.Automation)
}
