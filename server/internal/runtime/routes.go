package runtime

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/internal/runtime/agents"
	"github.com/kegryn/kegryn/server/internal/runtime/providers"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
)

func RegisterRoutes(
	router chi.Router,
	config huma.Config,
	m *Module,
	access, userAccess func(string) func(http.Handler) http.Handler,
) {
	RegisterOperations(router, config, m, access, userAccess)
	sessions.RegisterRoutes(router.With(access("calls")), m.Sessions)
}

func RegisterOperations(
	router chi.Router,
	config huma.Config,
	m *Module,
	access, userAccess func(string) func(http.Handler) http.Handler,
) {
	api := httpapi.Mount(router.With(access("voice-agents")), config, "")
	credentials := httpapi.Mount(router.With(userAccess("credentials")), config, "")
	agents.RegisterRoutes(api, m.Agents)
	tools.RegisterRoutes(api, m.Tools)
	providers.RegisterRoutes(api, credentials, m.Providers)
}
