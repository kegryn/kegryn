package api_keys

import (
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/identity/auth"
)

func RegisterRoutes(router chi.Router, service *Service, authService *auth.Service) {
	handler := NewHandler(service)
	router.Route("/tenants/{tenant_id}/api-keys", func(r chi.Router) {
		r.Use(auth.RequireSession(authService))
		r.Post("/", handler.Create)
		r.Get("/", handler.List)
		r.Delete("/{key_id}", handler.Revoke)
	})
}
