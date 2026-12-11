package platform

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/kegryn/kegryn/server/internal/governance/auditlog"
	"github.com/kegryn/kegryn/server/internal/governance/networking"
	"github.com/kegryn/kegryn/server/internal/governance/retention"
	"github.com/kegryn/kegryn/server/internal/platform/storage"
	"github.com/kegryn/kegryn/server/internal/platform/webhooks"
)

func RegisterRoutes(
	router chi.Router,
	module *Module,
	organizationAccess func(string) func(http.Handler) http.Handler,
) {
	webhooks.RegisterRoutes(
		router,
		module.Webhooks.Handler,
		organizationAccess("webhooks"),
	)
	auditlog.RegisterRoutes(router, module.Audit.Handler, organizationAccess("audit"))
	networking.RegisterRoutes(
		router,
		module.Networking.Handler,
		organizationAccess("networking"),
	)
	storage.RegisterRoutes(router, module.Storage.Handler, organizationAccess("storage"))
	retention.RegisterRoutes(
		router,
		module.Retention.Handler,
		organizationAccess("retention"),
	)
}
