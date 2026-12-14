package runtime

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/runtime/actions"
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
	actions.RegisterRoutes(router.With(userAccess("voice-agents")), m.Actions)
	agents.RegisterRoutes(router.With(access("voice-agents")), m.Agents)
	tools.RegisterRoutes(router.With(access("voice-agents")), m.Tools)
	providers.RegisterRoutes(router, m.Providers, access("voice-agents"), userAccess("credentials"))
	sessions.RegisterRoutes(router.With(access("calls")), m.Sessions)
}
