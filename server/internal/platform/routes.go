package platform

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/kegryn/kegryn/server/internal/platform/knowledge"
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
	knowledge.RegisterRoutes(router, module.Knowledge, organizationAccess("knowledge"))
	storage.RegisterRoutes(
		router,
		module.Storage.Handler,
		organizationAccess("storage"),
	)
}
