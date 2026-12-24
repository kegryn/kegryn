package platform

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"

	"github.com/kegryn/kegryn/server/internal/governance/auditlog"
	"github.com/kegryn/kegryn/server/internal/governance/networking"
	"github.com/kegryn/kegryn/server/internal/governance/retention"
	"github.com/kegryn/kegryn/server/internal/platform/storage"
	"github.com/kegryn/kegryn/server/internal/platform/webhooks"
)

func RegisterRoutes(
	router chi.Router,
	config huma.Config,
	module *Module,
	organizationAccess func(string) func(http.Handler) http.Handler,
) {
	webhooks.RegisterRoutes(router, config, module.Webhooks.Handler, organizationAccess("webhooks"))
	auditlog.RegisterRoutes(router, config, module.Audit.Handler, organizationAccess("audit"))
	networking.RegisterRoutes(
		router,
		config,
		module.Networking.Handler,
		organizationAccess("networking"),
	)
	storage.RegisterRoutes(router, config, module.Storage.Handler, organizationAccess("storage"))
	retention.RegisterRoutes(router, config, module.Retention.Handler, organizationAccess("retention"))
}
