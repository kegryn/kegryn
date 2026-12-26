package runtime

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/platform/httpapi"
	"github.com/kegryn/kegryn/server/internal/runtime/agents"
	"github.com/kegryn/kegryn/server/internal/runtime/providers"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
)

func RegisterRoutes(
	router chi.Router,
	m *Module,
	access, userAccess func(string) func(http.Handler) http.Handler,
) {
	api := httpapi.Mount(router.With(access("voice-agents")), "")
	credentials := httpapi.Mount(router.With(userAccess("credentials")), "")
	agents.RegisterRoutes(api, m.Agents)
	tools.RegisterRoutes(api, m.Tools)
	providers.RegisterRoutes(api, credentials, m.Providers)
	sessions.RegisterRoutes(httpapi.Mount(router.With(access("calls")), ""), m.Sessions)
}
