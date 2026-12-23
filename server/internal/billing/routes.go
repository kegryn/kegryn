package billing

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"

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
	config huma.Config,
	module *Module,
	userAccess func(string) func(http.Handler) http.Handler,
) {
	webhooks.RegisterRoutes(root, config, module.Webhooks)

	RegisterOperations(router, config, module, userAccess)
}

func RegisterOperations(
	router chi.Router,
	config huma.Config,
	module *Module,
	userAccess func(string) func(http.Handler) http.Handler,
) {
	api := httpapi.Mount(router.With(userAccess("billing")), config, "")

	overview.RegisterRoutes(api, module.Overview)
	plans.RegisterRoutes(api)
	entitlements.RegisterRoutes(api, module.Entitlements)
	wallet.RegisterRoutes(api, module.Wallet)
	usage.RegisterRoutes(api, module.UsageHandler)
	subscriptions.RegisterRoutes(api, module.Subscriptions)
	checkout.RegisterRoutes(api, module.Checkout)
	automation.RegisterRoutes(api, module.Automation)
}
