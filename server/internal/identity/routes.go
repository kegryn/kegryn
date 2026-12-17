package identity

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (m *Module) Register(r chi.Router, require func(http.Handler) http.Handler) {
	r.Post("/auth/flow", m.Auth.ServeHTTP)
	for _, path := range []string{"profile", "sessions", "logout", "logout-all", "revoke"} {
		r.With(require).Post("/auth/"+path, m.account(path))
	}
}
