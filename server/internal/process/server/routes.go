package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/billing"
	"github.com/kegryn/kegryn/server/internal/governance"
	"github.com/kegryn/kegryn/server/internal/identity"
	"github.com/kegryn/kegryn/server/internal/observability/logging"
	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"github.com/kegryn/kegryn/server/internal/platform"
	"github.com/kegryn/kegryn/server/internal/platform/config"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/internal/platform/middleware"
	runtimeapi "github.com/kegryn/kegryn/server/internal/runtime"
	"github.com/kegryn/kegryn/server/internal/telephony"
	"github.com/kegryn/kegryn/server/internal/tenancy"
)

func newRouter(cfg config.Config, logger *logging.Logger, modules *modules) *chi.Mux {
	router := chi.NewRouter()
	router.Use(
		middleware.Tracing(),
		middleware.Request(),
		middleware.Logging(logger),
		middleware.Metrics(modules.metrics),
		middleware.Recovery,
		middleware.Secure,
		middleware.CORS(cfg.CORSOrigins, cfg.IsDevelopment()),
	)

	registerHealthRoutes(router, modules)
	router.Handle("/metrics", metrics.Handler(modules.metrics))

	organizationAccess := func(resource string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			requireAuthenticated := modules.organizationsContext.RequireAuthenticated(modules.authn)
			requireAccess := modules.organizationsContext.RequireAccess(resource)
			return requireAuthenticated(
				modules.governance.Networking.Middleware.Enforce(
					modules.rateLimit.Handle(requireAccess(next)),
				),
			)
		}
	}
	userOrganizationAccess := func(resource string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			requireAccess := modules.organizationsContext.RequireAccess(resource)
			return modules.authn.RequireUser(
				modules.organizationsContext.Require(
					modules.governance.Networking.Middleware.Enforce(
						modules.rateLimit.Handle(requireAccess(next)),
					),
				),
			)
		}
	}
	organizationContextAccess := func(resource string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			requireAccess := modules.organizationsContext.RequireAccess(resource)
			return modules.organizationsContext.Require(
				modules.governance.Networking.Middleware.Enforce(
					modules.rateLimit.Handle(requireAccess(next)),
				),
			)
		}
	}

	router.Route(httpapi.VersionPath, func(r chi.Router) {
		r.Use(middleware.Browser(cfg.FrontendURL))
		r.Use(modules.rateLimit.HandleAuth)
		contracts := identity.Contracts()
		identity.RegisterRoutes(r, contracts, modules.identity, modules.authn.RequireUser)
		billing.RegisterRoutes(router, r, contracts, modules.billing, userOrganizationAccess)

		tenancy.RegisterRoutes(
			r,
			contracts,
			modules.tenancy,
			modules.authn.RequireUser,
			organizationContextAccess,
			userOrganizationAccess,
		)
		platform.RegisterRoutes(
			r,
			contracts, modules.platform,
			organizationAccess,
		)
		governance.RegisterRoutes(r, contracts, modules.governance, organizationAccess)
		runtimeapi.RegisterRoutes(r, contracts, modules.runtime, organizationAccess, userOrganizationAccess)
		telephony.RegisterRoutes(
			r,
			contracts,
			modules.telephony,
			organizationAccess,
			modules.platform.Idempotency.Middleware.Handle,
		)
	})

	return router
}
