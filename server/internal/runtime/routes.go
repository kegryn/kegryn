package runtime

import (
	"net/http"

	"github.com/go-chi/chi/v5"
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
	agents.RegisterRoutes(router, m.Agents, access("voice-agents"))
	tools.RegisterRoutes(router, m.Tools, access("voice-agents"))
	providers.RegisterRoutes(
		router,
		m.Providers,
		access("voice-agents"),
		userAccess("credentials"),
	)
	sessions.RegisterRoutes(router, m.Sessions, access("calls"))
}
