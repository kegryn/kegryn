package recovery

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
)

func RegisterRoutes(
	router chi.Router,
	config huma.Config,
	register func(httpapi.MountedAPI, string, string, string),
	requireOrigin func(http.Handler) http.Handler,
) {
	api := httpapi.Mount(router.With(requireOrigin), config, "")
	register(api, "startRecovery", "/auth/recovery", "recover")
	register(api, "resetPassword", "/auth/recovery/reset", "reset")
}
