package identity

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/identity/authentication"
	"github.com/kegryn/kegryn/server/internal/identity/sessions"
	"github.com/kegryn/kegryn/server/internal/identity/users"
)

func RegisterRoutes(router chi.Router, module *Module, requireUser func(http.Handler) http.Handler) {
	router.Route("/auth", func(r chi.Router) {
		r.Use(module.Auth.RequireOrigin)

		authentication.RegisterRoutes(r, module.Auth)
		r.Group(func(protected chi.Router) {
			protected.Use(requireUser)
			users.RegisterRoutes(protected, module.Profile)
			sessions.RegisterRoutes(protected, module.SessionHandler)
		})
	})
}
