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
	webhooks.RegisterRoutes(
		root,
		module.Webhooks,
	)

	RegisterOperations(router, module, userAccess)
}

func RegisterOperations(
	router chi.Router,
	module *Module,
	userAccess func(string) func(http.Handler) http.Handler,
) {
	overview.RegisterRoutes(
		router,
		module.Overview,
		userAccess("billing"),
	)
	plans.RegisterRoutes(
		router,
		userAccess("billing"),
	)
	entitlements.RegisterRoutes(
		router,
		module.Entitlements,
		userAccess("billing"),
	)
	wallet.RegisterRoutes(
		router,
		module.Wallet,
		userAccess("billing"),
	)
	usage.RegisterRoutes(
		router,
		module.UsageHandler,
		userAccess("billing"),
	)
	subscriptions.RegisterRoutes(
		router,
		module.Subscriptions,
		userAccess("billing"),
	)
	checkout.RegisterRoutes(
		router,
		module.Checkout,
		userAccess("billing"),
	)
	automation.RegisterRoutes(
		router,
		module.Automation,
		userAccess("billing"),
	)
}
