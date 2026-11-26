package auth

import (
	"github.com/go-chi/chi/v5"
)

// RegisterRoutes registers authenticated identity endpoints.
func RegisterRoutes(router chi.Router, service *Service) {
	handler := NewHandler(service)

	router.Route("/auth", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(RequireSession(service))
			r.Get("/me", handler.Me)
			r.Post("/provision", handler.Provision)
		})
	})
}
