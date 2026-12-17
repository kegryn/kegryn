package identity

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/identity/authentication"
	"github.com/kegryn/kegryn/server/internal/identity/challenges"
	"github.com/kegryn/kegryn/server/internal/identity/credentials"
	"github.com/kegryn/kegryn/server/internal/identity/recovery"
	"github.com/kegryn/kegryn/server/internal/identity/session"
	"github.com/kegryn/kegryn/server/internal/identity/users"
)

func RegisterRoutes(router chi.Router, module *Module, requireUser func(http.Handler) http.Handler) {
	router.Route("/auth", func(r chi.Router) {
		r.Use(module.Auth.RequireOrigin)
		authentication.RegisterRoutes(r, module.Auth)
		challenges.RegisterRoutes(r, module.Auth.Action)
		recovery.RegisterRoutes(r, module.Auth.Action)
		session.RegisterRoutes(r.With(requireUser), module.SessionHandler)
	})
	router.Route("/users", func(r chi.Router) {
		r.Use(module.Auth.RequireOrigin, requireUser)
		users.RegisterRoutes(r, module.Profile)
		credentials.RegisterRoutes(r, module.Credentials)
	})
}
