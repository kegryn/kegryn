package auth

import (
	"github.com/go-chi/chi/v5"

	"github.com/kegryn/kegryn/server/internal/identity/users"
)

// RegisterRoutes registers the authenticated application identity endpoints.
func RegisterRoutes(router chi.Router, authService *Service, userService *users.Service) {
	handler := NewHandler(userService)

	router.Route("/auth", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(RequireSession(authService))
			r.Get("/me", handler.Me)
			r.Post("/provision", handler.Provision)
		})
	})
}
