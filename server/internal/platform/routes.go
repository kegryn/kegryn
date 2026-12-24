package platform

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"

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
	storage.RegisterRoutes(router, config, module.Storage.Handler, organizationAccess("storage"))
}
