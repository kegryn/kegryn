package governance

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/kegryn/kegryn/server/internal/governance/auditlog"
	"github.com/kegryn/kegryn/server/internal/governance/networking"
	"github.com/kegryn/kegryn/server/internal/governance/retention"
)

func RegisterRoutes(
	router chi.Router,
	module *Module,
	organizationAccess func(string) func(http.Handler) http.Handler,
) {
	auditlog.RegisterRoutes(
		router,
		module.Audit.Handler,
		organizationAccess("audit"),
	)
	networking.RegisterRoutes(
		router,
		module.Networking.Handler,
		organizationAccess("networking"),
	)
	retention.RegisterRoutes(
		router,
		module.Retention.Handler,
		organizationAccess("retention"),
	)
}
