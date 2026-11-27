package tenant

import (
	"github.com/go-chi/chi/v5"
	"github.com/kegryn/kegryn/server/internal/identity/auth"
)

func RegisterRoutes(router chi.Router, service *Service, authService *auth.Service) {
	handler := NewHandler(service)

	router.Route("/tenants", func(r chi.Router) {
		r.Use(auth.RequireSession(authService))
		r.Post("/", handler.Create)
		r.Get("/", handler.List)
		r.Get("/{tenant_id}", handler.Get)
		r.Patch("/{tenant_id}", handler.Update)
		r.Delete("/{tenant_id}", handler.Delete)
	})
}
