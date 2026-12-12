package runtime

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/runtime/agents"
	"github.com/kegryn/kegryn/server/internal/runtime/sessions"
)

func RegisterRoutes(
	router chi.Router,
	m *Module,
	access, userAccess func(string) func(http.Handler) http.Handler,
) {
	router.Route("/runtime", func(r chi.Router) {
		agents.RegisterRoutes(r, m.Agents, access, userAccess)
		sessions.RegisterRoutes(r.With(access("calls")), m.Sessions)
	})
}
